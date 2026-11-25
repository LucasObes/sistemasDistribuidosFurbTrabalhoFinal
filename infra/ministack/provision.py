"""Provisionamento local: não usa endpoints nem credenciais da AWS real.

Uso:
  python provision.py                       cria/atualiza S3, SNS/SQS, RDS e os services ECS
  python provision.py set <serviço> K=V...  troca variáveis de ambiente de um único service ECS
  python provision.py scale <serviço> <n>   muda o número de tarefas de um service ECS
  python provision.py stop                  zera os services ECS e para o RDS
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

import boto3
import docker
import psycopg
from psycopg import sql
from botocore.exceptions import ClientError
from scaling import hold_manual_count, scaling_lock

ENDPOINT = os.environ["AWS_ENDPOINT_URL"]
REGION = "us-east-1"
CLUSTER = "streamhub"
PREFIX = f"arn:aws:sns:{REGION}:000000000000:streamhub-"
ROUTES = {
    "quota.events": ["QuotaRequested", "VideoPublished", "VideoRejected"],
    "video.events": ["QuotaReserved", "QuotaRejected", "VideoScanned"],
    "notification.events": ["VideoPublished", "VideoRejected"],
    "scanner.scan-requested": ["ScanRequested"],
    "importer.import-requested": ["ImportRequested"],
}

SERVICES = {"video": (8081, 18081), "quota": (8082, 18082),
            "notification": (8083, 18083), "importer": (8084, 18084),
            "scanner": (8090, None), "web": (80, 18080)}

# Tempo em que a mensagem fica invisível durante o processamento (renovado a cada terço do prazo
# enquanto o handler trabalha). Se o consumidor morrer (F2), ela volta para a fila depois desse prazo.
VISIBILITY_SECONDS = "10"
# Depois de uma falha, a mensagem volta para a fila após este atraso (F4 chega à DLQ em segundos).
RETRY_DELAY_SECONDS = "3"
MAX_RECEIVES = 4
# Long poll curto (os adaptadores usam o mesmo valor): o emulador pode entregar uma mensagem ao
# long poll aberto por uma tarefa que acabou de ser encerrada.
LONG_POLL_SECONDS = 2


def client(service):
    return boto3.client(service, endpoint_url=ENDPOINT, region_name=REGION)


def messaging():
    s3, sns, sqs = client("s3"), client("sns"), client("sqs")

    for bucket in ("staging", "videos"):
        try:
            s3.head_bucket(Bucket=bucket)
        except ClientError as error:
            if error.response["ResponseMetadata"]["HTTPStatusCode"] != 404:
                raise

            s3.create_bucket(Bucket=bucket)

    topics = {event: sns.create_topic(Name="streamhub-" + event)["TopicArn"]

              for events in ROUTES.values() for event in events}

    for name, events in ROUTES.items():
        name = name.replace(".", "-")
        dead = sqs.create_queue(QueueName=name + "-dlq")["QueueUrl"]
        dead_arn = sqs.get_queue_attributes(QueueUrl=dead, AttributeNames=["QueueArn"])["Attributes"]["QueueArn"]
        url = sqs.create_queue(QueueName=name)["QueueUrl"]
        arn = sqs.get_queue_attributes(QueueUrl=url, AttributeNames=["QueueArn"])["Attributes"]["QueueArn"]

        # set_queue_attributes também atualiza filas criadas por versões anteriores do script.
        sqs.set_queue_attributes(QueueUrl=url, Attributes={
            "VisibilityTimeout": VISIBILITY_SECONDS, "ReceiveMessageWaitTimeSeconds": str(LONG_POLL_SECONDS),
            "RedrivePolicy": json.dumps({"deadLetterTargetArn": dead_arn, "maxReceiveCount": MAX_RECEIVES}),
            "Policy": json.dumps({
                "Version": "2012-10-17", "Statement": [{"Effect": "Allow",
                "Principal": {"Service": "sns.amazonaws.com"}, "Action": "sqs:SendMessage",
                "Resource": arn, "Condition": {"ArnEquals": {"aws:SourceArn": [topics[e] for e in events]}}}]
            }),
        })

        subscribed = {s["TopicArn"] for s in sns.list_subscriptions()["Subscriptions"] if s["Endpoint"] == arn}

        for event in events:
            if topics[event] not in subscribed:
                sns.subscribe(TopicArn=topics[event], Protocol="sqs", Endpoint=arn,
                              Attributes={"RawMessageDelivery": "true"})


def resume_rds_containers():
    """O PostgreSQL do RDS é um contêiner criado pelo MiniStack, fora do Compose.

    Depois de reiniciar a máquina ou o Docker ele fica parado; aqui ele é retomado.
    """

    for container in docker.from_env().containers.list(
            all=True, filters={"label": ["ministack=rds", "db_id=streamhub"]}):

        if container.status != "running":
            print(f"Resuming RDS container {container.name}", flush=True)
            container.start()


def database():
    rds = client("rds")

    try:
        rds.describe_db_instances(DBInstanceIdentifier="streamhub")
        resume_rds_containers()
    except rds.exceptions.DBInstanceNotFoundFault:
        rds.create_db_instance(DBInstanceIdentifier="streamhub", DBInstanceClass="db.t3.micro",
                               Engine="postgres", EngineVersion="17", AllocatedStorage=20,
                               MasterUsername="postgres", MasterUserPassword="streamhub-local")

    for _ in range(90):
        instance = rds.describe_db_instances(DBInstanceIdentifier="streamhub")["DBInstances"][0]

        if instance.get("DBInstanceStatus") == "stopped":
            rds.start_db_instance(DBInstanceIdentifier="streamhub")

        endpoint = instance.get("Endpoint")

        if endpoint:
            try:
                connection = psycopg.connect(host=endpoint["Address"], port=endpoint["Port"],
                    user="postgres", password="streamhub-local", dbname="postgres", autocommit=True, connect_timeout=3)
                break
            except psycopg.OperationalError:
                pass

        time.sleep(2)
    else:
        raise RuntimeError("RDS PostgreSQL did not become ready")

    with connection:
        for name in ("accounts", "video", "quota", "notification", "importer"):
            if not connection.execute("SELECT 1 FROM pg_roles WHERE rolname=%s", (name,)).fetchone():
                connection.execute(sql.SQL("CREATE ROLE {} LOGIN PASSWORD {}").format(sql.Identifier(name), sql.Literal(name)))

            if not connection.execute("SELECT 1 FROM pg_database WHERE datname=%s", (name,)).fetchone():
                connection.execute(sql.SQL("CREATE DATABASE {} OWNER {}").format(sql.Identifier(name), sql.Identifier(name)))

    return endpoint


def environment(name, endpoint):
    host, port = endpoint["Address"], endpoint["Port"]
    env = {"BROKER_DRIVER": "sqs", "AWS_ENDPOINT_URL": ENDPOINT, "AWS_REGION": REGION,
           "AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test", "SNS_TOPIC_PREFIX": PREFIX,
           "SQS_VISIBILITY_SECONDS": VISIBILITY_SECONDS, "SQS_RETRY_DELAY_SECONDS": RETRY_DELAY_SECONDS,
           "STORAGE_DRIVER": "s3", "S3_ENDPOINT": ENDPOINT,
           "S3_PUBLIC_ENDPOINT": "http://localhost:4566", "S3_FORCE_PATH_STYLE": "true",
           "VIDEO_API_URL": "http://host.docker.internal:18081"}

    if name == "scanner":
        env.update(SCANNER_DRIVER=os.environ.get("SCANNER_DRIVER", "eicar"),
                   SCANNER_INFECTED_RATE=os.environ.get("SCANNER_INFECTED_RATE", "0"),
                   SCANNER_LATENCY_MS=os.environ.get("SCANNER_LATENCY_MS", "0"),
                   SCANNER_LATENCY_JITTER_MS=os.environ.get("SCANNER_LATENCY_JITTER_MS", "0"),
                   SCANNER_FAIL_RATE=os.environ.get("SCANNER_FAIL_RATE", "0"))
    elif name == "video":
        env["SCAN_TIMEOUT_SECONDS"] = os.environ.get("SCAN_TIMEOUT_SECONDS", "60")

    if name in ("quota", "notification"):
        env["DATABASE_URL"] = f"Host={host};Port={port};Database={name};Username={name};Password={name}"
    elif name in ("video", "importer"):
        env["DATABASE_URL"] = f"postgres://{name}:{name}@{host}:{port}/{name}"
    elif name == "web":
        env.update(ACCOUNTS_DSN=f"pgsql:host={host};port={port};dbname=accounts",
                   ACCOUNTS_USER="accounts", ACCOUNTS_PASSWORD="accounts",
                   QUOTA_API_URL="http://host.docker.internal:18082",
                   NOTIFICATION_API_URL="http://host.docker.internal:18083",
                   IMPORTER_API_URL="http://host.docker.internal:18084",
                   COOKIE_VALIDATION_KEY="streamhub-ministack-development-only")

    return env


def container_definition(name, env):
    internal, external = SERVICES[name]
    # As imagens só existem no Docker local. Sem versionConsistency, o ECS consulta o registry
    # (três tentativas que falham) antes de cada deploy e sobe uma tarefa por vez.
    container = {"name": name, "image": f"streamhub-ministack/{name}:dev", "essential": True,
                 "versionConsistency": "disabled",
                 "environment": [{"name": k, "value": v} for k, v in sorted(env.items())],
                 "extraHosts": [{"hostname": "host.docker.internal", "ipAddress": "host-gateway"}]}

    if external:
        container["portMappings"] = [{"containerPort": internal, "hostPort": external}]

    return container


def apply(ecs, name, env, desired):
    """Registra uma nova revisão da task definition e troca as tarefas do service."""
    task = ecs.register_task_definition(family="streamhub-" + name, networkMode="bridge",
                                         containerDefinitions=[container_definition(name, env)])
    task = task["taskDefinition"]["taskDefinitionArn"]
    existing = ecs.describe_services(cluster=CLUSTER, services=[name])["services"]

    if existing and existing[0]["status"] == "ACTIVE" and not SERVICES[name][1]:
        # Sem porta no host (scanner): deploy contínuo do ECS, sem zerar o service. Zerar
        # brigaria com o controlador de escala, que mantém o mínimo de tarefas.
        ecs.update_service(cluster=CLUSTER, service=name, taskDefinition=task, desiredCount=desired)
        wait_rollout(ecs, name, task)
    elif existing and existing[0]["status"] == "ACTIVE":
        # Portas fixas locais: encerra a revisão anterior antes da substituição.
        ecs.update_service(cluster=CLUSTER, service=name, desiredCount=0)

        for _ in range(120):
            if not ecs.list_tasks(cluster=CLUSTER, serviceName=name, desiredStatus="RUNNING")["taskArns"]:
                break

            time.sleep(0.5)
        else:
            raise RuntimeError(f"Previous ECS tasks did not stop: {name}")

        ecs.update_service(cluster=CLUSTER, service=name, taskDefinition=task, desiredCount=desired)
    else:
        ecs.create_service(cluster=CLUSTER, serviceName=name, taskDefinition=task, desiredCount=desired)


def wait_rollout(ecs, name, task):
    """Espera a nova revisão rodar e as tarefas antigas terminarem (a configuração já vale).

    Uma tarefa antiga ainda encerrando poderia receber mensagens com a configuração anterior.
    """

    for _ in range(180):
        arns = ecs.list_tasks(cluster=CLUSTER, serviceName=name, desiredStatus="RUNNING")["taskArns"]
        tasks = ecs.describe_tasks(cluster=CLUSTER, tasks=arns)["tasks"] if arns else []
        running = [t for t in tasks if t.get("lastStatus") == "RUNNING"]
        stopping = ecs.list_tasks(cluster=CLUSTER, serviceName=name, desiredStatus="STOPPED")["taskArns"]
        old = ecs.describe_tasks(cluster=CLUSTER, tasks=stopping)["tasks"] if stopping else []

        if (running and all(t["taskDefinitionArn"] == task for t in tasks)
                and all(t.get("lastStatus") == "STOPPED" for t in old)):
            # Deixa expirar algum long poll que as tarefas antigas tenham deixado aberto.
            time.sleep(LONG_POLL_SECONDS + 1)

            return

        time.sleep(0.5)

    raise RuntimeError(f"ECS rollout did not finish: {name}")


def wait_ready(ecs, names, expected=None):
    for _ in range(480):
        try:
            services = ecs.describe_services(cluster=CLUSTER, services=names)["services"]

            if len(services) != len(names) or any(s["runningCount"] < s["desiredCount"] for s in services):
                time.sleep(0.5)
                continue

            if expected and any(s["runningCount"] < expected.get(s["serviceName"], 0)
                                or s["desiredCount"] < expected.get(s["serviceName"], 0) for s in services):
                time.sleep(0.5)
                continue

            for name in names:
                external = SERVICES[name][1]

                if external:
                    urllib.request.urlopen(f"http://host.docker.internal:{external}/health", timeout=3).close()

            return
        except (OSError, urllib.error.URLError):
            time.sleep(0.5)

    raise RuntimeError("ECS HTTP health checks failed; inspect task container logs")


def deploy(endpoint):
    ecs = client("ecs")
    ecs.create_cluster(clusterName=CLUSTER)

    for name in SERVICES:
        print(f"Provisioning ECS service: {name}", flush=True)
        apply(ecs, name, environment(name, endpoint), 2 if name == "scanner" else 1)

    wait_ready(ecs, list(SERVICES))
    print("MiniStack ready: http://localhost:18080", flush=True)


def current(ecs, name):
    service = ecs.describe_services(cluster=CLUSTER, services=[name])["services"][0]
    definition = ecs.describe_task_definition(taskDefinition=service["taskDefinition"])["taskDefinition"]
    env = {item["name"]: item["value"] for item in definition["containerDefinitions"][0]["environment"]}

    return env, service["desiredCount"]


def set_environment(name, assignments):
    """Troca variáveis de um único service (ex.: SCANNER_FAIL_RATE=1 para a F1) sem reprovisionar tudo."""

    if name not in SERVICES or not assignments or any("=" not in a for a in assignments):
        raise SystemExit("usage: provision.py set <service> KEY=VALUE [KEY=VALUE...]")

    ecs = client("ecs")
    env, desired = current(ecs, name)
    env.update(a.split("=", 1) for a in assignments)
    apply(ecs, name, env, max(desired, 1))
    wait_ready(ecs, [name])
    print(f"{name}: " + ", ".join(assignments), flush=True)


def scale(name, count):
    if name not in SERVICES or SERVICES[name][1] and count > 1:
        raise SystemExit("only services without host ports (scanner) can run several tasks")

    ecs = client("ecs")

    with scaling_lock():
        if name == "scanner":
            hold_manual_count(count)

        ecs.update_service(cluster=CLUSTER, service=name, desiredCount=count)

    wait_ready(ecs, [name], expected={name: count})

    print(f"{name}: desiredCount={count}", flush=True)


def stop():
    ecs = client("ecs")

    for name in SERVICES:
        existing = ecs.describe_services(cluster=CLUSTER, services=[name])["services"]

        if existing and existing[0]["status"] == "ACTIVE":
            ecs.update_service(cluster=CLUSTER, service=name, desiredCount=0)

    client("rds").stop_db_instance(DBInstanceIdentifier="streamhub")


if __name__ == "__main__":
    if ENDPOINT != "http://ministack:4566":
        raise RuntimeError("This provisioner is restricted to local MiniStack")

    command = sys.argv[1:2]

    if command == ["stop"]:
        stop()
    elif command == ["set"] and len(sys.argv) >= 4:
        set_environment(sys.argv[2], sys.argv[3:])
    elif command == ["scale"] and len(sys.argv) == 4:
        scale(sys.argv[2], int(sys.argv[3]))
    elif not command:
        print("Provisioning S3, SNS and SQS", flush=True)
        messaging()
        print("Provisioning RDS PostgreSQL", flush=True)
        deploy(database())
    else:
        raise SystemExit(__doc__)
