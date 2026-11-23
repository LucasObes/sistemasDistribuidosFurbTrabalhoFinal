"""Provisionamento local: não usa endpoints nem credenciais da AWS real."""
import json
import os
import sys
import time
import urllib.request

import boto3
import psycopg
from psycopg import sql
from botocore.exceptions import ClientError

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
        url = sqs.create_queue(QueueName=name, Attributes={
            "VisibilityTimeout": "60", "ReceiveMessageWaitTimeSeconds": "20",
            "RedrivePolicy": json.dumps({"deadLetterTargetArn": dead_arn, "maxReceiveCount": 4}),
        })["QueueUrl"]
        arn = sqs.get_queue_attributes(QueueUrl=url, AttributeNames=["QueueArn"])["Attributes"]["QueueArn"]
        sqs.set_queue_attributes(QueueUrl=url, Attributes={"Policy": json.dumps({
            "Version": "2012-10-17", "Statement": [{"Effect": "Allow",
            "Principal": {"Service": "sns.amazonaws.com"}, "Action": "sqs:SendMessage",
            "Resource": arn, "Condition": {"ArnEquals": {"aws:SourceArn": [topics[e] for e in events]}}}]
        })})

        for event in events:
            sns.subscribe(TopicArn=topics[event], Protocol="sqs", Endpoint=arn,
                          Attributes={"RawMessageDelivery": "true"})


def database():
    rds = client("rds")

    try:
        rds.describe_db_instances(DBInstanceIdentifier="streamhub")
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


def deploy(endpoint):
    ecs = client("ecs")
    ecs.create_cluster(clusterName=CLUSTER)
    host, port = endpoint["Address"], endpoint["Port"]
    common = {"BROKER_DRIVER": "sqs", "AWS_ENDPOINT_URL": ENDPOINT, "AWS_REGION": REGION,
              "AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test", "SNS_TOPIC_PREFIX": PREFIX,
              "STORAGE_DRIVER": "s3", "S3_ENDPOINT": ENDPOINT,
              "S3_PUBLIC_ENDPOINT": "http://localhost:4566", "S3_FORCE_PATH_STYLE": "true",
              "VIDEO_API_URL": "http://host.docker.internal:18081",
              "SCANNER_DRIVER": os.environ.get("SCANNER_DRIVER", "eicar"),
              "SCANNER_LATENCY_MS": os.environ.get("SCANNER_LATENCY_MS", "0"),
              "SCANNER_FAIL_RATE": os.environ.get("SCANNER_FAIL_RATE", "0"),
              "SCAN_TIMEOUT_SECONDS": os.environ.get("SCAN_TIMEOUT_SECONDS", "60")}

    for name, (internal, external) in SERVICES.items():
        print(f"Provisioning ECS service: {name}", flush=True)
        env = dict(common)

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

        container = {"name": name, "image": f"streamhub-ministack/{name}:dev", "essential": True,
                     "environment": [{"name": k, "value": v} for k, v in env.items()],
                     "extraHosts": [{"hostname": "host.docker.internal", "ipAddress": "host-gateway"}]}

        if external:
            container["portMappings"] = [{"containerPort": internal, "hostPort": external}]

        task = ecs.register_task_definition(family="streamhub-" + name, networkMode="bridge",
                                             containerDefinitions=[container])["taskDefinition"]["taskDefinitionArn"]
        existing = ecs.describe_services(cluster=CLUSTER, services=[name])["services"]

        if existing and existing[0]["status"] == "ACTIVE":
            # Portas fixas locais: encerra a revisão anterior antes da substituição.
            ecs.update_service(cluster=CLUSTER, service=name, desiredCount=0)

            for _ in range(60):
                if not ecs.list_tasks(cluster=CLUSTER, serviceName=name, desiredStatus="RUNNING")["taskArns"]:
                    break

                time.sleep(1)
            else:
                raise RuntimeError(f"Previous ECS tasks did not stop: {name}")

            ecs.update_service(cluster=CLUSTER, service=name, taskDefinition=task, desiredCount=2 if name == "scanner" else 1)
        else:
            ecs.create_service(cluster=CLUSTER, serviceName=name, taskDefinition=task,
                               desiredCount=2 if name == "scanner" else 1)

    for _ in range(120):
        try:
            services = ecs.describe_services(cluster=CLUSTER, services=list(SERVICES))["services"]

            if len(services) != len(SERVICES) or any(s["runningCount"] < s["desiredCount"] for s in services):
                time.sleep(2)
                continue

            for _, (_, external) in SERVICES.items():
                if external:
                    urllib.request.urlopen(f"http://host.docker.internal:{external}/health", timeout=3).close()

            print("MiniStack ready: http://localhost:18080", flush=True)
            return
        except (OSError, urllib.error.URLError):
            time.sleep(2)

    raise RuntimeError("ECS HTTP health checks failed; inspect task container logs")


if __name__ == "__main__":
    if ENDPOINT != "http://ministack:4566":
        raise RuntimeError("This provisioner is restricted to local MiniStack")

    if sys.argv[1:] == ["stop"]:
        ecs = client("ecs")

        for name in SERVICES:
            existing = ecs.describe_services(cluster=CLUSTER, services=[name])["services"]

            if existing and existing[0]["status"] == "ACTIVE":
                ecs.update_service(cluster=CLUSTER, service=name, desiredCount=0)

        client("rds").stop_db_instance(DBInstanceIdentifier="streamhub")
    else:
        print("Provisioning S3, SNS and SQS", flush=True)
        messaging()
        print("Provisioning RDS PostgreSQL", flush=True)
        endpoint = database()
        deploy(endpoint)
