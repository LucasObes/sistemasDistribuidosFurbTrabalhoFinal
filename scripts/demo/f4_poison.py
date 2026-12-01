"""F4: mensagem venenosa (poison message).

O que acontece
  O roteiro publica duas mensagens que nenhum consumidor consegue processar: um VideoPublished sem
  videoId/ownerId e um corpo que nem é JSON. Cada uma chega ao notification e ao quota. O consumidor tenta
  algumas vezes e, ao passar do limite de entregas, a mensagem vai para a fila de mensagens mortas (DLQ):
  - RabbitMQ: x-delivery-limit=3 nas filas quorum;
  - SQS: maxReceiveCount=4 na redrive policy.
  A fila principal não trava: uma mensagem válida publicada logo depois é processada normalmente.

O que o roteiro verifica
  - as DLQs notification.events.dlq e quota.events.dlq receberam as 2 mensagens;
  - as filas principais ficaram vazias (nada preso);
  - o notification tentou mais de uma vez antes de desistir (logs "attempt=");
  - a mensagem válida virou notificação.

Como conferir no sistema
  - python scripts/demo/monitor.py: notification-events-dlq e quota-events-dlq ganham +2.
  - Corpo das mensagens mortas:
      aws --endpoint-url http://localhost:4566 sqs receive-message --queue-url http://localhost:4566/000000000000/notification-events-dlq
  - Tentativas: docker logs $(docker ps -q --filter ancestor=streamhub-ministack/notification:dev) 2>&1 | Select-String attempt=
  - Local (--local): RabbitMQ http://localhost:15672 > Queues, filas *.dlq, botão "Get messages".

Uso
  python scripts/demo/f4_poison.py [--local]
"""
import uuid

from common import check, envelope, finish, info, new_user_id, step, wait_for
from environments import from_args

QUEUES = ("notification.events", "quota.events")

env = from_args()


def dlq_counts():
    return {queue: env.queue(f"{queue}.dlq")[0] for queue in QUEUES}


before = dlq_counts()
info("DLQs antes: " + "  ".join(f"{q}.dlq={n}" for q, n in before.items()))
invalid_id = str(uuid.uuid4())

step("Falha: publicando duas mensagens venenosas")
env.publish("VideoPublished", envelope("VideoPublished", "f4", {"title": "sem videoId nem ownerId"}, invalid_id))
env.publish("VideoPublished", "isto não é json {{{")

step("A fila continua viva? Publicando uma mensagem válida logo depois")
owner = new_user_id()
video_id = str(uuid.uuid4())
env.publish("VideoPublished", envelope("VideoPublished", video_id, {
    "videoId": video_id, "ownerId": owner, "ownerName": "f4-teste", "title": f"F4 depois do veneno {video_id[:8]}"}))

delivered = wait_for(lambda: len(env.notifications(owner)) >= 1, "notificação da mensagem válida", 60)

info("Aguardando as venenosas esgotarem as tentativas e caírem nas DLQs...")
wait_for(lambda: all(n >= before[q] + 2 for q, n in dlq_counts().items()), "mensagens nas DLQs", 120)
after = dlq_counts()
attempts = env.logs("notification", "5m").count(f"messageId={invalid_id}, attempt=")

step("Verificações")

for queue in QUEUES:
    check(after[queue] >= before[queue] + 2, f"{queue}.dlq recebeu as 2 mensagens ({before[queue]} -> {after[queue]})")

check(wait_for(lambda: all(sum(env.queue(q)) == 0 for q in QUEUES), "filas principais vazias", 60),
      "filas principais sem mensagens presas")
check(attempts > 1, f"notification tentou a mensagem inválida mais de uma vez antes da DLQ ({attempts} tentativas)")
check(delivered, "a mensagem válida publicada depois do veneno foi processada normalmente")

finish(env, "F4 mensagem venenosa")
