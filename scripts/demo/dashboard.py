"""Monitor visual passivo: python scripts/demo/dashboard.py [--local] [--port 18085]."""
import argparse
import json
import mimetypes
import threading
import time
from collections import deque
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

from observability.collector import Collector

ASSETS = Path(__file__).resolve().parent / "observability" / "public"
GROUPS = ("health", "containers", "queues", "ecs", "storage", "videos", "messaging", "effects", "logs", "cpu")


def now():
    return datetime.now(timezone.utc).isoformat()


class Monitor:
    def __init__(self, collector, interval=3):
        self.collector = collector
        self.interval = interval
        self.lock = threading.Lock()
        self.stop = threading.Event()
        self.groups = {}

        self.events = deque(maxlen=250)
        self.samples = deque(maxlen=120)
        self.seen_logs = deque(maxlen=1500)
        self.history_id = None
        self.sequence = 0
        self.started = now()

    def event(self, level, source, message, video_id=None):
        self.sequence += 1
        self.events.appendleft({"id": self.sequence, "at": now(), "level": level, "source": source,
                                "message": message, "videoId": video_id})

    def changes(self, name, old, data):
        if name == "health" and old is not None:
            previous = {r["service"]: r for r in old}

            for row in data:
                if row["service"] in previous and row["ok"] != previous[row["service"]]["ok"]:
                    self.event("ok" if row["ok"] else "error", row["service"], "API recuperada" if row["ok"] else "API indisponível")

        if name == "containers" and old is not None:
            previous = {r["id"]: r for r in old}

            for row in data:
                before = previous.get(row["id"])

                if before is None:
                    self.event("info", row["service"], f"Contêiner detectado: {row['id']}")
                elif (row["running"], row["paused"]) != (before["running"], before["paused"]):
                    state = "pausado" if row["paused"] else ("em execução" if row["running"] else "parado")
                    self.event("warning" if row["paused"] or not row["running"] else "ok", row["service"], f"Contêiner {row['id']} {state}")

                if before and row.get("networks") != before.get("networks"):
                    self.event("warning", row["service"], f"Redes do contêiner {row['id']}: {', '.join(row.get('networks', [])) or 'sem rede'}")

            for key in previous.keys() - {r["id"] for r in data}:
                self.event("warning", previous[key]["service"], f"Contêiner deixou de ser observado: {key}")

        if name == "queues" and old is not None:
            previous = {r["name"]: r for r in old}

            for row in data:
                delta = row["dlq"] - previous.get(row["name"], {}).get("dlq", row["dlq"])

                if delta > 0:
                    self.event("error", row["name"], f"DLQ recebeu +{delta} mensagem(ns)")

        if name == "ecs" and old is not None:
            previous = {r["service"]: r for r in old}

            for row in data:
                before = previous.get(row["service"])

                if before and row["desired"] != before["desired"]:
                    self.event("info", row["service"], f"ECS desiredCount: {before['desired']} → {row['desired']}")

        if name == "messaging" and old is not None:
            previous = {r["database"]: r for r in old}

            for row in data:
                before = previous.get(row["database"], {})

                if "pending" in row and "pending" in before and row["pending"] != before["pending"]:
                    self.event("warning" if row["pending"] else "ok", row["database"], f"Outbox pendente: {before['pending']} → {row['pending']}")

        if name == "videos":
            history = sorted(data["history"], key=lambda r: r["id"])

            if self.history_id is not None:
                for row in history:
                    if row["id"] > self.history_id:
                        level = "error" if row["status"].startswith("REJECTED") else "info"
                        self.event(level, "saga", f"{row['status']} · {row.get('note') or ''}", row["video_id"])

            self.history_id = max([r["id"] for r in history] + [self.history_id or 0])

        if name == "logs":
            for row in data:
                key = (row["container"], row["line"])

                if key not in self.seen_logs:
                    self.seen_logs.append(key)
                    level = "warning" if any(t in row["line"].lower() for t in ("error", "failed", "discarded", "duplicate", "timeout")) else "info"
                    self.event(level, row["service"], row["line"])

    def update(self, name, data=None, error=None):
        with self.lock:
            previous = self.groups.get(name, {})

            if error is not None:
                if not previous.get("error"):
                    self.event("error", name, f"Leitura indisponível: {error}")

                self.groups[name] = {**previous, "error": str(error), "attemptAt": now()}

                return

            if previous.get("error"):
                self.event("ok", name, "Leitura recuperada")

            self.changes(name, previous.get("data"), data)
            self.groups[name] = {"data": data, "at": now(), "attemptAt": now(), "error": None}

    def cycle(self):
        with ThreadPoolExecutor(max_workers=len(GROUPS)) as pool:
            futures = {pool.submit(getattr(self.collector, name)): name for name in GROUPS}

            for future in as_completed(futures):
                name = futures[future]

                try:
                    self.update(name, future.result())
                except Exception as error:
                    self.update(name, error=str(error))

        with self.lock:
            def total(group, key):
                current = self.groups.get(group, {})

                if current.get("error") or "data" not in current:
                    return None

                if any(r.get("error") for r in current["data"]):
                    return None

                return sum(r.get(key, 0) for r in current["data"] if not r.get("error"))

            self.samples.append({"at": now(), "ready": total("queues", "ready"), "active": total("queues", "active"),
                                 "dlq": total("queues", "dlq"), "outbox": total("messaging", "pending")})

    def snapshot(self):
        with self.lock:
            return {"at": now(), "started": self.started, "mode": "RabbitMQ / local" if self.collector.local else "MiniStack / ECS",
                    "interval": self.interval, "groups": dict(self.groups), "events": list(self.events), "samples": list(self.samples)}

    def loop(self):
        while not self.stop.is_set():
            started = time.monotonic()
            self.cycle()
            self.stop.wait(max(0.2, self.interval - (time.monotonic() - started)))


def handler_for(monitor):
    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            path = urlsplit(self.path).path

            if path == "/api/snapshot":
                payload = json.dumps(monitor.snapshot(), ensure_ascii=False).encode()
                content_type = "application/json; charset=utf-8"
            else:
                files = {"/": "index.html", "/dashboard.css": "dashboard.css", "/dashboard.js": "dashboard.js"}

                if path not in files:
                    self.send_error(404)
                    return

                target = ASSETS / files[path]
                payload = target.read_bytes()
                content_type = mimetypes.guess_type(str(target))[0] or "application/octet-stream"

            self.send_response(200)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(payload)))
            self.send_header("Cache-Control", "no-store")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.send_header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'")
            self.end_headers()

            try:
                self.wfile.write(payload)
            except (BrokenPipeError, ConnectionResetError):
                pass

        def log_message(self, *_args):
            pass

    return Handler


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--local", action="store_true")
    parser.add_argument("--port", type=int, default=18085)
    parser.add_argument("--interval", type=float, default=3)
    parser.add_argument("--once", action="store_true", help="Coleta uma amostra JSON e encerra")
    args = parser.parse_args()

    if args.interval < 1 or not 1 <= args.port <= 65535:
        parser.error("Use intervalo >= 1 segundo e porta entre 1 e 65535")

    try:
        collector = Collector(local=args.local)
    except ImportError:
        parser.error("Instale as dependências: python -m pip install -r scripts/demo/requirements.txt")

    monitor = Monitor(collector, args.interval)

    if args.once:
        monitor.cycle()
        print(json.dumps(monitor.snapshot(), ensure_ascii=False))
        return

    server = ThreadingHTTPServer(("127.0.0.1", args.port), handler_for(monitor))
    worker = threading.Thread(target=monitor.loop, daemon=True)
    worker.start()
    print(f"Monitor: http://127.0.0.1:{args.port} · somente leitura · Ctrl+C para encerrar", flush=True)

    try:
        server.serve_forever(poll_interval=0.3)
    except KeyboardInterrupt:
        pass
    finally:
        monitor.stop.set()
        server.server_close()
        worker.join(timeout=12)


if __name__ == "__main__":
    main()
