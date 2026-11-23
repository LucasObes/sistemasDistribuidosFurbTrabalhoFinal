"""Operações AWS usadas pelos roteiros de falha (scripts/ministack). Somente MiniStack local.

Os textos chegam em base64 para não depender das regras de aspas do PowerShell.
  python tools.py publish <TipoDoEvento> <base64>   publica no tópico SNS do tipo (fan-out)
  python tools.py send <fila> <base64>              envia direto para uma fila SQS
  python tools.py queues                            mensagens visíveis/em processamento por fila (JSON)
  python tools.py exists <bucket> <chave>           o objeto existe no S3? (true/false)
"""
import base64
import json
import sys

from botocore.exceptions import ClientError

from provision import ENDPOINT, PREFIX, client


def text(value):
    return base64.b64decode(value).decode("utf-8")


def queue_url(sqs, name):
    return sqs.get_queue_url(QueueName=name.replace(".", "-"))["QueueUrl"]


def queues():
    sqs = client("sqs")
    result = {}

    for url in sqs.list_queues().get("QueueUrls", []):
        attributes = sqs.get_queue_attributes(QueueUrl=url, AttributeNames=[
            "ApproximateNumberOfMessages", "ApproximateNumberOfMessagesNotVisible"])["Attributes"]
        result[url.rsplit("/", 1)[-1]] = {
            "visible": int(attributes.get("ApproximateNumberOfMessages", 0)),
            "inFlight": int(attributes.get("ApproximateNumberOfMessagesNotVisible", 0)),
        }

    return result


def exists(bucket, key):
    try:
        client("s3").head_object(Bucket=bucket, Key=key)
        return True
    except ClientError:
        return False


if __name__ == "__main__":
    if ENDPOINT != "http://ministack:4566":
        raise RuntimeError("These tools are restricted to local MiniStack")

    args = sys.argv[1:]

    if args[:1] == ["publish"] and len(args) == 3:
        client("sns").publish(TopicArn=PREFIX + args[1], Message=text(args[2]))
    elif args[:1] == ["send"] and len(args) == 3:
        sqs = client("sqs")
        sqs.send_message(QueueUrl=queue_url(sqs, args[1]), MessageBody=text(args[2]))
    elif args == ["queues"]:
        print(json.dumps(queues()))
    elif args[:1] == ["exists"] and len(args) == 3:
        print(json.dumps(exists(args[1], args[2])))
    else:
        raise SystemExit(__doc__)
