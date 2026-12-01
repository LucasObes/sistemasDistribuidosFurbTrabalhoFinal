"""Consultas passivas e com prazo para o painel de diagnóstico da demonstração."""
import json
import subprocess
import time
import urllib.request
from base64 import b64encode
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone

SERVICES = ("web", "video", "quota", "notification", "importer", "scanner")
DATABASES = ("video", "quota", "notification", "importer")
QUEUES = ("video.events", "quota.events", "scanner.scan-requested", "notification.events", "importer.import-requested")
FAULT_OPTIONS = ("SCANNER_FAIL_RATE", "SCANNER_INFECTED_RATE", "SCAN_TIMEOUT_SECONDS")


def command(*args):
    result = subprocess.run(args, capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=8)

    if result.returncode:
        raise RuntimeError((result.stderr or result.stdout).strip()[-700:])

    return result.stdout


class Collector:
    def __init__(self, local=False, runner=command):
        self.local = local
        self.run = runner
        self.ports = dict(zip(SERVICES, (8080, 8081, 8082, 8083, 8084) if local else (18080, 18081, 18082, 18083, 18084)))
        self.aws = {}

        if not local:
            import boto3
            from botocore.config import Config

            session = boto3.Session(aws_access_key_id="test", aws_secret_access_key="test", region_name="us-east-1")
            config = Config(connect_timeout=2, read_timeout=2, retries={"total_max_attempts": 1})

            self.aws = {name: session.client(name, endpoint_url="http://localhost:4566", config=config)

                        for name in ("sqs", "s3", "ecs")}

    def health(self):
        def probe(item):
            name, port = item
            started = time.monotonic()

            try:
                with urllib.request.urlopen(f"http://localhost:{port}/health", timeout=2) as response:
                    return {"service": name, "ok": response.status == 200, "ms": round((time.monotonic() - started) * 1000)}
            except Exception as error:
                return {"service": name, "ok": False, "error": str(error)}

        with ThreadPoolExecutor(max_workers=5) as pool:
            return list(pool.map(probe, self.ports.items()))

    def containers(self):
        filters = ["--filter", "label=com.docker.compose.project=streamhub-local"] if self.local else []
        ids = self.run("docker", "ps", "-aq", *filters).split()

        if not ids:
            return []

        inspected = json.loads(self.run("docker", "inspect", *ids[:150]))
        rows = []

        for item in inspected:
            name = item["Name"].lstrip("/")
            labels = item["Config"].get("Labels") or {}

            service = labels.get("com.docker.compose.service", "") if self.local else ""

            if not self.local:
                service = next((s for s in SERVICES if name.startswith("ministack-ecs-") and name.endswith("-" + s)), "")

                if name.startswith("ministack-rds-"):
                    service = "postgres"

                if not service and labels.get("com.docker.compose.project") == "streamhub-ministack":
                    service = labels.get("com.docker.compose.service", "")

            if not service or service in ("provision",) or service.startswith("image-") or service.endswith("-image"):
                continue

            state = item["State"]
            running = state.get("Running", False)

            if not running:
                finished = state.get("FinishedAt", "")

                try:
                    age = time.time() - datetime.fromisoformat(finished.replace("Z", "+00:00")).timestamp()
                except ValueError:
                    age = 9999

                if age > 120:
                    continue

            options = dict(e.split("=", 1) for e in item["Config"].get("Env", []) if "=" in e)
            rows.append({"id": item["Id"][:12], "name": name, "service": service,
                         "running": running, "paused": state.get("Paused", False),
                         "health": state.get("Health", {}).get("Status", state.get("Status")),
                         "restarts": item.get("RestartCount", 0),
                         "networks": list(item.get("NetworkSettings", {}).get("Networks", {})),
                         "options": {k: options[k] for k in FAULT_OPTIONS if k in options}})

        return rows

    def cpu(self):
        rows = self.containers()
        ids = [r["id"] for r in rows if r["running"] and not r["paused"]]

        if not ids:
            return []

        raw = self.run("docker", "stats", "--no-stream", "--format", "{{json .}}", *ids)
        return [json.loads(line) for line in raw.splitlines() if line.strip()]

    def queues(self):
        if self.local:
            request = urllib.request.Request("http://localhost:15672/api/queues/%2F",
                                             headers={"Authorization": "Basic " + b64encode(b"streamhub:streamhub").decode()})

            with urllib.request.urlopen(request, timeout=3) as response:
                queues = {q["name"]: q for q in json.load(response)}

            return [{"name": name, "ready": queues[name].get("messages_ready", 0),
                     "active": queues[name].get("messages_unacknowledged", 0),
                     "dlq": queues[name + ".dlq"].get("messages", 0)} for name in QUEUES]

        def read(name):
            sqs = self.aws["sqs"]

            def attributes(queue):
                url = sqs.get_queue_url(QueueName=queue.replace(".", "-"))["QueueUrl"]
                return sqs.get_queue_attributes(QueueUrl=url, AttributeNames=[
                    "ApproximateNumberOfMessages", "ApproximateNumberOfMessagesNotVisible"])["Attributes"]

            main, dead = attributes(name), attributes(name + ".dlq")
            return {"name": name, "ready": int(main.get("ApproximateNumberOfMessages", 0)),
                    "active": int(main.get("ApproximateNumberOfMessagesNotVisible", 0)),
                    "dlq": sum(int(dead.get(k, 0)) for k in ("ApproximateNumberOfMessages", "ApproximateNumberOfMessagesNotVisible"))}

        with ThreadPoolExecutor(max_workers=5) as pool:
            return list(pool.map(read, QUEUES))

    def ecs(self):
        if self.local:
            return []

        response = self.aws["ecs"].describe_services(cluster="streamhub", services=list(SERVICES))

        if response.get("failures"):
            raise RuntimeError(str(response["failures"]))

        return [{"service": s["serviceName"], "desired": s["desiredCount"], "running": s["runningCount"],
                 "pending": s.get("pendingCount", 0)} for s in response["services"]]

    def storage(self):
        if self.local:
            return {"mode": "volume local; contagem S3 não se aplica"}

        result = {}

        for bucket in ("staging", "videos"):
            count, size = 0, 0
            pages = self.aws["s3"].get_paginator("list_objects_v2").paginate(Bucket=bucket, PaginationConfig={"MaxItems": 10000})

            for page in pages:
                objects = page.get("Contents", [])
                count += len(objects)
                size += sum(o["Size"] for o in objects)

            result[bucket] = {"count": count, "bytes": size, "limited": count >= 10000}

        return result

    def sql(self, database, query):
        if self.local:
            ids = self.run("docker", "ps", "-q", "--filter", "label=com.docker.compose.project=streamhub-local",
                           "--filter", "label=com.docker.compose.service=postgres").split()
        else:
            ids = self.run("docker", "ps", "-q", "--filter", "label=ministack=rds", "--filter", "label=db_id=streamhub").split()

        if not ids:
            raise RuntimeError("Contêiner PostgreSQL não encontrado")

        raw = self.run("docker", "exec", "-e", "PGOPTIONS=-c statement_timeout=3000 -c default_transaction_read_only=on",
                       ids[0], "psql", "-X", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", database, "-tAc", query)
        return json.loads(raw.strip() or "null")

    def videos(self):
        return self.sql("video", """SELECT json_build_object(
            'counts', (SELECT coalesce(json_object_agg(status,n),'{}'::json) FROM (SELECT status,count(*) n FROM videos GROUP BY status) c),
            'recent', (SELECT coalesce(json_agg(v),'[]'::json) FROM (SELECT id,title,owner_id,status,reason,updated_at FROM videos ORDER BY updated_at DESC LIMIT 30) v),
            'history', (SELECT coalesce(json_agg(h),'[]'::json) FROM (SELECT id,video_id,status,note,created_at FROM video_history ORDER BY id DESC LIMIT 60) h))""")

    def messaging(self):
        def read(database):
            try:
                data = self.sql(database, """SELECT json_build_object(
                    'pending',(SELECT count(*) FROM outbox WHERE published_at IS NULL),
                    'inbox',(SELECT count(*) FROM processed_messages),
                    'recent',(SELECT coalesce(json_agg(e),'[]'::json) FROM
                        (SELECT message_id,type,created_at FROM outbox WHERE published_at IS NULL ORDER BY id DESC LIMIT 5) e))""")
                return {"database": database, **data}
            except Exception as error:
                return {"database": database, "error": str(error)}

        with ThreadPoolExecutor(max_workers=4) as pool:
            return list(pool.map(read, DATABASES))

    def effects(self):
        result = {}

        owners = self.sql("video", "SELECT coalesce(json_agg(owner_id),'[]'::json) FROM (SELECT owner_id FROM videos ORDER BY updated_at DESC LIMIT 20) v")
        owner_ids = ",".join(str(int(owner)) for owner in owners) or "0"

        for database, query in {
            "quota": f"SELECT coalesce(json_agg(q),'[]'::json) FROM (SELECT user_id,used,quota_limit FROM quotas WHERE user_id IN ({owner_ids}) ORDER BY user_id) q",
            "notification": "SELECT coalesce(json_agg(n),'[]'::json) FROM (SELECT id,user_id,message,created_at FROM notifications ORDER BY id DESC LIMIT 15) n",
        }.items():
            try:
                result[database] = self.sql(database, query)
            except Exception as error:
                result[database] = {"error": str(error)}

        return result

    def logs(self):
        rows = [r for r in self.containers() if r["service"] in SERVICES + ("autoscaler",) and not r["paused"]]

        def read(row):
            try:
                result = subprocess.run(["docker", "logs", "--timestamps", "--since", "20s", "--tail", "40", row["id"]],
                                        capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=3)
                lines = (result.stdout + result.stderr).splitlines()
                return [{"service": row["service"], "container": row["id"], "line": line[:1600]} for line in lines

                        if any(term in line.lower() for term in ("error", "failed", "duplicate", "scanning", "published", "rejected", "desiredcount", "timeout", "timed out", "discarded", "reserved", "released"))]
            except subprocess.TimeoutExpired:
                return []

        with ThreadPoolExecutor(max_workers=8) as pool:
            return sorted([line for batch in pool.map(read, rows) for line in batch], key=lambda r: r["line"]) [-120:]
