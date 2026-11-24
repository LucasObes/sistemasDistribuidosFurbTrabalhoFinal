"""F3: mensagem duplicada.

O que acontece
  O roteiro publica a MESMA mensagem VideoPublished (mesmo messageId) 5 vezes direto no broker, sem passar
  pelo outbox, como se o broker tivesse reentregado. Brokers garantem "pelo menos uma vez", então
  duplicatas acontecem de verdade.

O que o roteiro verifica
  - o inbox (tabela processed_messages do notification) registrou o messageId uma única vez;
  - o dono recebeu exatamente 1 notificação;
  - os logs do notification mostram "duplicate <messageId> ignored" nas outras 4 entregas.

Como conferir no sistema
  - Inbox:
      docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d notification -c "select * from processed_messages where message_id='<messageId>'"
  - Logs: docker logs $(docker ps -q --filter ancestor=streamhub-ministack/notification:dev) 2>&1 | Select-String duplicate
  - Notificações: http://localhost:18083/notifications?userId=<dono>
  - Local (--local): RabbitMQ http://localhost:15672 > Queues > notification.events, gráfico "Message rates".

Uso
  python scripts/demo/f3_duplicates.py [--local]
"""
import uuid

from common import check, envelope, finish, info, new_user_id, step, wait_for
from environments import from_args

COPIES = 5

env = from_args()
owner = new_user_id()
video_id = str(uuid.uuid4())
message_id = str(uuid.uuid4())
tag = video_id[:8]
body = envelope("VideoPublished", video_id,
                {"videoId": video_id, "ownerId": owner, "ownerName": "f3-teste", "title": f"Teste de duplicata {tag}"},
                message_id)

step(f"Falha: a mesma mensagem publicada {COPIES} vezes (messageId={message_id})")
routed = sum(env.publish("VideoPublished", body) for _ in range(COPIES))
info(f"{routed} de {COPIES} publicações aceitas pelo broker")


def ignored():
    return env.logs("notification", "3m").count(f"duplicate {message_id} ignored")


wait_for(lambda: ignored() >= COPIES - 1, "entregas duplicadas descartadas", 60)
notifications = [n for n in env.notifications(owner) if tag in n.get("message", "")]
inbox = int(env.sql("notification", f"SELECT count(*) FROM processed_messages WHERE message_id = '{message_id}'"))

step("Verificações")
check(routed == COPIES, f"todas as {COPIES} cópias foram aceitas pelo broker ({routed})")
check(inbox == 1, f"inbox registrou o messageId uma única vez ({inbox})")
check(len(notifications) == 1, f"dono recebeu exatamente 1 notificação ({len(notifications)})")
check(ignored() == COPIES - 1, f"as outras {COPIES - 1} entregas foram ignoradas como duplicata ({ignored()})")

finish(env, "F3 mensagem duplicada")
