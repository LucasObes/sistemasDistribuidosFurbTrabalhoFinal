"""Os dois ambientes em que os roteiros rodam (padrão Strategy, como no resto do projeto).

  MiniStack  docker compose up --build              (padrão) AWS local: SNS/SQS, S3, RDS e ECS
  Local      docker compose -f docker-compose.local.yml up --build
             RabbitMQ, PostgreSQL em contêiner e storage em volume, sem nuvem

Os roteiros só usam a interface comum (upload, set_env, publish, queue, sql...) e não sabem em qual
ambiente estão. O padrão é o MiniStack; a flag --local escolhe o modo RabbitMQ.

O MiniStack precisa do boto3 (pip install -r scripts/demo/requirements.txt). O modo local usa só a
biblioteca padrão do Python.
"""
import json
import os
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
import uuid
from base64 import b64encode
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from common import info, step

ROOT = Path(__file__).resolve().parents[2]
HTTP_SERVICES = ("web", "video", "quota", "notification", "importer")
APP_SERVICES = ("video", "scanner", "quota", "notification", "importer")
MAIN_QUEUES = ("video.events", "quota.events", "scanner.scan-requested", "notification.events", "importer.import-requested")
OUTBOX_DATABASES = ("video", "quota", "notification", "importer")


def run(*args, check=True):
    """Executa um comando (docker...) na raiz do repositório e devolve stdout + stderr."""
    result = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, encoding="utf-8", errors="replace")

    if check and result.returncode != 0:
        raise RuntimeError(f"{' '.join(args)} falhou:\n{result.stderr or result.stdout}")

    return result


def http(method, url, body=None, headers=None, timeout=30):
    """Requisição HTTP; devolve (status, json). Respostas 4xx/5xx não lançam exceção."""
    request = urllib.request.Request(url, data=body, method=method, headers=headers or {})

    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read()

            return response.status, json.loads(raw) if raw else None
    except urllib.error.HTTPError as error:
        return error.code, None


def get(url):
    status, body = http("GET", url)

    if status != 200:
        raise RuntimeError(f"GET {url} respondeu {status}")

    return body


def multipart(fields, content):
    """Monta um formulário multipart/form-data com campos de texto e um arquivo 'file'."""
    boundary = uuid.uuid4().hex
    parts = [f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'.encode()

             for name, value in fields.items()]
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="teste.mp4"\r\n'
                 f'Content-Type: video/mp4\r\n\r\n'.encode() + content + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())

    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


class Environment:
    """Parte comum: a API HTTP dos serviços é igual nos dois modos, só mudam as portas."""

    name = ""
    ports = {}

    def url(self, service, path):
        return f"http://localhost:{self.ports[service]}{path}"

    def set_env(self, service, **variables):
        self.configure({service: variables})

    # ---------- API HTTP ----------

    def send_upload(self, user, title, content=b"streamhub teste", timeout=30):
        """POST /videos como o web faz (headers X-User-Id/X-User-Name). Devolve (status, corpo)."""
        body, content_type = multipart({"title": title}, content)
        headers = {"Content-Type": content_type, "X-User-Id": str(user), "X-User-Name": f"teste-{user}"}

        return http("POST", self.url("video", "/videos"), body, headers, timeout)

    def upload(self, user, title, content=b"streamhub teste"):
        status, body = self.send_upload(user, title, content)

        if status != 202:
            raise RuntimeError(f"upload respondeu {status}, esperado 202")

        return body["id"]

    def video(self, video_id):
        return get(self.url("video", f"/videos/{video_id}"))["video"]

    def videos(self, user):
        return get(self.url("video", f"/videos?ownerId={user}")) or []

    def quota(self, user):
        return get(self.url("quota", f"/quotas/{user}"))

    def notifications(self, user):
        return get(self.url("notification", f"/notifications?userId={user}")) or []

    def review(self, video_id, approved, reason):
        body = json.dumps({"approved": approved, "reason": reason, "reviewer": "roteiro"}).encode()
        status, _ = http("POST", self.url("video", f"/videos/{video_id}/review"), body,
                         {"Content-Type": "application/json; charset=utf-8"})

        if status >= 300:
            raise RuntimeError(f"revisão respondeu {status}")

    def reject_test_videos(self, user):
        """Limpeza: reprova os vídeos de teste em revisão (a compensação apaga o staging e devolve a cota)."""

        for video in self.videos(user):
            if video["status"] == "IN_REVIEW":
                self.review(video["id"], False, "vídeo de teste")

    # ---------- Consultas que valem para os dois modos ----------

    def history(self, video_id):
        """Linha do tempo da saga (tabela video_history), em ordem."""
        rows = self.sql("video", f"SELECT status FROM video_history WHERE video_id = '{video_id}' ORDER BY id")

        return rows.split()

    def show_history(self, video_id):
        self.show_sql("video", f"SELECT status, note, created_at FROM video_history WHERE video_id = '{video_id}' ORDER BY id")

    def healthy(self):
        for service in HTTP_SERVICES:
            if http("GET", self.url(service, "/health"), timeout=5)[0] != 200:
                return False

        containers = self.scanner_containers()

        if len(containers) < self.scanner_expected():
            return False

        states = run("docker", "inspect", "-f", "{{.State.Health.Status}}", *containers).stdout.split()

        return all(state == "healthy" for state in states)

    def backlog(self):
        """Mensagens prontas + em processamento somando as filas principais (as DLQs ficam de fora)."""
        return sum(sum(self.queue(name)) for name in MAIN_QUEUES)

    def pending_outbox(self):
        return sum(int(self.sql(db, "SELECT count(*) FROM outbox WHERE published_at IS NULL")) for db in OUTBOX_DATABASES)

    def show_sql(self, database, query):
        print(self.sql(database, query, table=True), flush=True)

    def container_logs(self, containers, since):
        output = []

        for container in containers:
            result = run("docker", "logs", "--since", since, container, check=False)
            output.append(result.stdout + result.stderr)

        return "\n".join(output)


class Local(Environment):
    """docker-compose.local.yml: RabbitMQ, PostgreSQL em contêiner e storage em volume."""

    name = "local (RabbitMQ)"
    ports = {"web": 8080, "video": 8081, "quota": 8082, "notification": 8083, "importer": 8084}

    rabbit_api = "http://localhost:15672/api"
    rabbit_auth = "Basic " + b64encode(b"streamhub:streamhub").decode()
    where_to_look = ("RabbitMQ: http://localhost:15672 (streamhub/streamhub), aba Queues\n"
                     "    Filas e réplicas ao vivo: python scripts/demo/monitor.py --local")

    def __init__(self):
        self.saved = {}

        self.touched = set()

    def compose(self, *args, check=True):
        return run("docker", "compose", "-f", str(ROOT / "docker-compose.local.yml"), *args, check=check)

    def up(self, *services, replicas=None):
        """Recria os serviços; o docker-compose.local.yml lê ${VAR:-padrão} do ambiente deste processo."""
        scale = ["--scale", f"{services[0]}={replicas}"] if replicas else []
        self.compose("up", "-d", "--no-deps", "--wait", *scale, *services)

    def configure(self, changes):
        """changes = {serviço: {VAR: valor}}; recria todos os serviços com um único docker compose up."""

        for variables in changes.values():
            for name, value in variables.items():
                self.saved.setdefault(name, os.environ.get(name))
                os.environ[name] = str(value)

        self.touched.update(changes)
        info("Recriando " + "; ".join(f"{service} com " + " ".join(f"{k}={v}" for k, v in variables.items())

                                      for service, variables in changes.items()))
        self.up(*changes)

    def scale(self, service, replicas):
        self.touched.add(service)
        info(f"docker compose -f docker-compose.local.yml up --scale {service}={replicas}")
        self.up(service, replicas=replicas)

    def restore(self):
        """Volta as variáveis ao valor anterior e recria os serviços tocados (também ressuscita réplica morta)."""

        for name, value in self.saved.items():
            if value is None:
                os.environ.pop(name, None)
            else:
                os.environ[name] = value

        if self.touched:
            info(f"Recriando {', '.join(sorted(self.touched))} com a configuração padrão")
            self.up(*sorted(self.touched))

        self.saved.clear()
        self.touched.clear()

    def publish(self, event_type, body):
        """Publica direto no exchange 'events' pela API de gerenciamento (sem passar pelo outbox)."""
        request = json.dumps({"properties": {"delivery_mode": 2, "content_type": "application/json"},
                              "routing_key": event_type, "payload": body, "payload_encoding": "string"}).encode()
        _, result = http("POST", f"{self.rabbit_api}/exchanges/%2F/events/publish", request,
                         {"Authorization": self.rabbit_auth, "Content-Type": "application/json"})

        return bool(result and result.get("routed"))

    def queue(self, name):
        """(prontas, em processamento) de uma fila. A API de gerenciamento atualiza a cada ~5 s."""
        request = urllib.request.Request(f"{self.rabbit_api}/queues/%2F/{urllib.parse.quote(name, safe='')}",
                                         headers={"Authorization": self.rabbit_auth})

        with urllib.request.urlopen(request, timeout=10) as response:
            data = json.loads(response.read())

        return data.get("messages_ready", 0), data.get("messages_unacknowledged", 0)

    def scanner_containers(self):
        return self.compose("ps", "-q", "scanner").stdout.split()

    def scanner_expected(self):
        return int(os.environ.get("SCANNER_REPLICAS", "2"))

    def app_containers(self):
        return [c for service in APP_SERVICES for c in self.compose("ps", "-q", service).stdout.split()]

    def logs(self, service, since="10m"):
        result = self.compose("logs", "--no-log-prefix", "--since", since, service, check=False)

        return result.stdout + result.stderr

    def sql(self, database, query, table=False):
        flags = ["-c"] if table else ["-tAc"]

        return self.compose("exec", "-T", "postgres", "psql", "-U", "postgres", "-d", database, *flags, query).stdout.strip()

    def staged(self, video_id):
        return self.compose("exec", "-T", "video", "test", "-f", f"/data/staging/{video_id}.mp4", check=False).returncode == 0

    def broker_down(self):
        info("docker compose -f docker-compose.local.yml stop rabbitmq")
        self.compose("stop", "rabbitmq")

    def broker_up(self):
        info("docker compose -f docker-compose.local.yml start rabbitmq")
        self.compose("start", "rabbitmq")


class MiniStack(Environment):
    """docker-compose.yml: SNS/SQS, S3, RDS e ECS emulados pelo MiniStack."""

    name = "MiniStack (AWS local: SNS/SQS, S3, RDS, ECS)"
    ports = {"web": 18080, "video": 18081, "quota": 18082, "notification": 18083, "importer": 18084}

    compose_file = str(ROOT / "docker-compose.yml")
    topic_prefix = "arn:aws:sns:us-east-1:000000000000:streamhub-"
    network = "streamhub-ministack"
    where_to_look = ("Filas SQS, réplicas do scanner e CPU ao vivo: python scripts/demo/monitor.py\n"
                     "    Filas pela AWS CLI: aws --endpoint-url http://localhost:4566 sqs list-queues")

    def __init__(self):
        try:
            import boto3
        except ImportError:
            sys.exit("O modo MiniStack precisa do boto3: pip install -r scripts/demo/requirements.txt")

        session = boto3.session.Session(aws_access_key_id="test", aws_secret_access_key="test", region_name="us-east-1")
        self.aws = {name: session.client(name, endpoint_url="http://localhost:4566") for name in ("sqs", "sns", "s3", "ecs")}

        self.saved = {}

        self.scaled = {}

        self.reconnect_if_isolated()

    def reconnect_if_isolated(self):
        """Se uma F6 foi interrompida no meio, o MiniStack ficou fora da rede: reconecta antes de começar."""
        container = self.ministack_container()

        if not container:
            sys.exit("MiniStack não está rodando: docker compose up -d --build")

        networks = run("docker", "inspect", "-f", "{{json .NetworkSettings.Networks}}", container).stdout

        if self.network not in networks:
            info("MiniStack estava fora da rede (F6 interrompida?); reconectando")
            self.broker_up()

    def provision(self, *args):
        """Roda infra/ministack/provision.py (set/scale) dentro da rede do MiniStack.

        Usa docker exec no contêiner do autoscaler, que tem a mesma imagem e já está rodando; um
        "docker compose run" criaria um contêiner novo a cada chamada (mais lento).
        """
        tools = run("docker", "ps", "-q", "--filter", "label=com.docker.compose.project=streamhub-ministack",
                    "--filter", "label=com.docker.compose.service=autoscaler").stdout.split()

        if tools:
            run("docker", "exec", tools[0], "python", "provision.py", *args)
        else:
            run("docker", "compose", "-f", self.compose_file, "run", "--rm", "--no-deps", "-T", "provision",
                "python", "provision.py", *args)

    def deploy(self, assignments):
        """assignments = {serviço: ["VAR=valor", ...]}; um rollout ECS por serviço, todos em paralelo."""

        with ThreadPoolExecutor(max_workers=max(1, len(assignments))) as pool:
            list(pool.map(lambda item: self.provision("set", item[0], *item[1]), assignments.items()))

    def task_environment(self, service):
        ecs = self.aws["ecs"]
        definition = ecs.describe_services(cluster="streamhub", services=[service])["services"][0]["taskDefinition"]
        container = ecs.describe_task_definition(taskDefinition=definition)["taskDefinition"]["containerDefinitions"][0]

        return {item["name"]: item["value"] for item in container["environment"]}

    def configure(self, changes):
        """changes = {serviço: {VAR: valor}}; cada serviço ganha uma nova revisão da task definition."""
        assignments = {}

        for service, variables in changes.items():
            current = self.task_environment(service)

            if all(current.get(k) == str(v) for k, v in variables.items()):
                info(f"{service} já está com " + " ".join(f"{k}={v}" for k, v in variables.items()))
                continue

            saved = self.saved.setdefault(service, {})

            for name in variables:
                saved.setdefault(name, current.get(name, ""))

            assignments[service] = [f"{k}={v}" for k, v in variables.items()]
            info(f"Nova revisão da task definition de {service} ({' '.join(assignments[service])})")

        if assignments:
            info("Aguardando o rollout do ECS (alguns segundos)")
            self.deploy(assignments)

    def scale(self, service, replicas):
        self.scaled.setdefault(service, self.aws["ecs"].describe_services(
            cluster="streamhub", services=[service])["services"][0]["desiredCount"])
        info(f"ECS: desiredCount de {service} = {replicas}")
        self.provision("scale", service, str(replicas))

    def restore(self):
        assignments = {service: [f"{k}={v}" for k, v in saved.items()] for service, saved in self.saved.items()}

        for service, values in assignments.items():
            info(f"Restaurando {service}: {' '.join(values)}")

        for service, replicas in self.scaled.items():
            info(f"ECS: desiredCount de {service} volta a {replicas}")
            self.provision("scale", service, str(replicas))

        self.deploy(assignments)
        self.saved.clear()
        self.scaled.clear()

    def publish(self, event_type, body):
        """Publica no tópico SNS do tipo; o SNS entrega a todas as filas SQS assinantes (fan-out)."""
        self.aws["sns"].publish(TopicArn=self.topic_prefix + event_type, Message=body)

        return True

    def queue(self, name):
        sqs = self.aws["sqs"]
        url = sqs.get_queue_url(QueueName=name.replace(".", "-"))["QueueUrl"]
        attributes = sqs.get_queue_attributes(QueueUrl=url, AttributeNames=[
            "ApproximateNumberOfMessages", "ApproximateNumberOfMessagesNotVisible"])["Attributes"]

        return int(attributes["ApproximateNumberOfMessages"]), int(attributes["ApproximateNumberOfMessagesNotVisible"])

    def task_containers(self, service):
        """Contêineres das tarefas ECS (o MiniStack cria um contêiner Docker por tarefa)."""
        return run("docker", "ps", "-q", "--filter", f"ancestor=streamhub-ministack/{service}:dev").stdout.split()

    def scanner_containers(self):
        return self.task_containers("scanner")

    def scanner_desired(self):
        return self.aws["ecs"].describe_services(cluster="streamhub", services=["scanner"])["services"][0]["desiredCount"]

    def scanner_expected(self):
        return max(2, self.scanner_desired())

    def app_containers(self):
        return [c for service in APP_SERVICES for c in self.task_containers(service)]

    def logs(self, service, since="10m"):
        return self.container_logs(self.task_containers(service), since)

    def rds_container(self):
        containers = run("docker", "ps", "-q", "--filter", "label=ministack=rds", "--filter", "label=db_id=streamhub").stdout.split()

        if not containers:
            raise RuntimeError("contêiner PostgreSQL do RDS não encontrado")

        return containers[0]

    def sql(self, database, query, table=False):
        flags = ["-c"] if table else ["-tAc"]

        return run("docker", "exec", self.rds_container(), "psql", "-U", "postgres", "-d", database, *flags, query).stdout.strip()

    def staged(self, video_id):
        try:
            self.aws["s3"].head_object(Bucket="staging", Key=f"{video_id}.mp4")

            return True
        except Exception:
            return False

    def ministack_container(self):
        return run("docker", "compose", "-f", self.compose_file, "ps", "-q", "ministack").stdout.strip()

    def broker_down(self):
        """Desconecta o MiniStack da rede: SNS/SQS (e o S3) somem para as tarefas, que seguem rodando.

        Parar o contêiner removeria também as tarefas ECS e o PostgreSQL do RDS (queda da "região" inteira).
        """
        info(f"docker network disconnect {self.network} <ministack>")
        run("docker", "network", "disconnect", self.network, self.ministack_container())

    def broker_up(self):
        info(f"docker network connect --alias ministack {self.network} <ministack>")
        run("docker", "network", "connect", "--alias", "ministack", self.network, self.ministack_container())


def from_args():
    """Escolhe o ambiente (MiniStack, ou Local com --local) e mostra onde acompanhar o roteiro."""

    if "-h" in sys.argv or "--help" in sys.argv:
        print(sys.modules["__main__"].__doc__ or "")
        sys.exit(0)

    env = Local() if "--local" in sys.argv else MiniStack()
    step(f"Ambiente: {env.name}")
    info("Onde acompanhar: " + env.where_to_look)

    return env
