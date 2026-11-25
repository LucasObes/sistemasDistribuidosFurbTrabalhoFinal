"""Verifica que falhas parciais não apagam evidências e que o monitor não interfere na aplicação."""
import json
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from types import SimpleNamespace

from dashboard import Monitor, handler_for
from observability.collector import Collector


class MonitorTests(unittest.TestCase):
    def setUp(self):
        self.monitor = Monitor(SimpleNamespace(local=False))

    def test_failed_source_preserves_last_success_and_recovers(self):
        original = [{"name": "queue", "ready": 3, "active": 1, "dlq": 0}]
        self.monitor.update("queues", original)
        self.monitor.update("queues", error="broker indisponível")
        failed = self.monitor.snapshot()["groups"]["queues"]
        self.assertEqual(original, failed["data"])
        self.assertEqual("broker indisponível", failed["error"])
        self.monitor.update("health", [{"service": "video", "ok": True}])
        self.assertTrue(self.monitor.snapshot()["groups"]["health"]["data"][0]["ok"])
        self.monitor.update("queues", original)
        self.assertIsNone(self.monitor.snapshot()["groups"]["queues"]["error"])
        self.assertEqual("Leitura recuperada", self.monitor.snapshot()["events"][0]["message"])

    def test_history_and_logs_are_not_repeated_on_each_poll(self):
        self.monitor.update("videos", {"history": [{"id": 1, "video_id": "v1", "status": "SCANNING", "note": ""}]})

        self.assertEqual(0, len(self.monitor.events))
        current = {"history": [{"id": 2, "video_id": "v1", "status": "REJECTED", "note": "SCAN_TIMEOUT"}]}

        self.monitor.update("videos", current)
        self.monitor.update("videos", current)
        self.assertEqual(1, len(self.monitor.events))
        log = [{"service": "video", "container": "123", "line": "late or duplicate scan result discarded"}]
        self.monitor.update("logs", log)
        self.monitor.update("logs", log)
        self.assertEqual(2, len(self.monitor.events))

    def test_dlq_paused_replica_and_network_changes_generate_events(self):
        row = {"id": "123", "service": "scanner", "running": True, "paused": False, "networks": ["demo"]}

        self.monitor.update("containers", [row])
        self.monitor.update("containers", [{**row, "paused": True, "networks": []}])
        self.monitor.update("queues", [{"name": "notifications", "dlq": 0}])
        self.monitor.update("queues", [{"name": "notifications", "dlq": 2}])
        text = " ".join(e["message"] for e in self.monitor.events)
        self.assertIn("pausado", text)
        self.assertIn("sem rede", text)
        self.assertIn("DLQ recebeu +2", text)

    def test_timeline_is_bounded(self):
        for index in range(300):
            self.monitor.event("info", "test", str(index))

        self.assertEqual(250, len(self.monitor.events))

    def test_http_endpoint_is_read_only_and_path_traversal_is_denied(self):
        server = ThreadingHTTPServer(("127.0.0.1", 0), handler_for(self.monitor))
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        url = f"http://127.0.0.1:{server.server_port}"

        try:
            with urllib.request.urlopen(url + "/api/snapshot") as response:
                self.assertEqual("MiniStack / ECS", json.load(response)["mode"])

            for path, method, expected in (("/../collector.py", "GET", 404), ("/api/snapshot", "POST", 501)):
                with self.assertRaises(urllib.error.HTTPError) as error:
                    urllib.request.urlopen(urllib.request.Request(url + path, method=method))

                self.assertEqual(expected, error.exception.code)
                error.exception.close()
        finally:
            server.shutdown()
            server.server_close()
            worker.join()

    def test_ecs_container_name_takes_precedence_over_inherited_build_labels(self):
        container = {"Id": "abc123", "Name": "/ministack-ecs-abc123-scanner", "State": {"Running": True},
                     "Config": {"Labels": {"com.docker.compose.project": "streamhub-ministack", "com.docker.compose.service": "scanner-image"}, "Env": []}}

        def runner(*args):
            return json.dumps([container]) if "inspect" in args else "abc123"

        collector = Collector(local=True, runner=runner)
        collector.local = False
        self.assertEqual("scanner", collector.containers()[0]["service"])


if __name__ == "__main__":
    unittest.main()
