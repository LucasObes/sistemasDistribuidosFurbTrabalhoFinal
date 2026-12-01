"""Controlador local de escala; não representa Application Auto Scaling da AWS."""
import logging
import math
import os
import time

from provision import CLUSTER, client
from scaling import manual_floor, scaling_lock

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s")
minimum = int(os.environ.get("SCANNER_MIN_TASKS", "2"))
maximum = int(os.environ.get("SCANNER_MAX_TASKS", "6"))
target = int(os.environ.get("SCANNER_BACKLOG_PER_TASK", "5"))
cooldown = int(os.environ.get("SCANNER_SCALE_IN_SECONDS", "300"))

if not 1 <= minimum <= maximum or target < 1 or cooldown < 1:
    raise ValueError("Invalid scanner scaling configuration")

ecs, sqs = client("ecs"), client("sqs")
idle_since = time.monotonic()

while True:
    try:
        url = sqs.get_queue_url(QueueName="scanner-scan-requested")["QueueUrl"]
        attributes = sqs.get_queue_attributes(QueueUrl=url, AttributeNames=[
            "ApproximateNumberOfMessages", "ApproximateNumberOfMessagesNotVisible"])["Attributes"]
        pending = int(attributes.get("ApproximateNumberOfMessages", 0))
        active = int(attributes.get("ApproximateNumberOfMessagesNotVisible", 0))

        with scaling_lock():
            service = ecs.describe_services(cluster=CLUSTER, services=["scanner"])["services"][0]
            desired = service["desiredCount"]
            floor = max(minimum, manual_floor())
            required = max(floor, min(maximum, math.ceil((pending + active) / target)))

            if pending or active:
                idle_since = time.monotonic()

            if required > desired or (not pending and not active and desired > floor
                                      and time.monotonic() - idle_since >= cooldown):
                count = required if required > desired else floor
                ecs.update_service(cluster=CLUSTER, service="scanner", desiredCount=count)
                logging.info("scanner desiredCount=%s pending=%s inFlight=%s", count, pending, active)
                idle_since = time.monotonic()
    except Exception:
        logging.exception("Scanner scaling failed; retrying")

    time.sleep(10)
