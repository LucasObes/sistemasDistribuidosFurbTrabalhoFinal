"""F6: broker fora do ar.

O que acontece
  Com tudo rodando, o roteiro derruba o broker por 30 s:
  - MiniStack: desconecta o contêiner do MiniStack da rede. SNS/SQS somem para as tarefas ECS, que
    continuam rodando com o banco no RDS. Parar o MiniStack removeria também as tarefas e o RDS.
  - local (--local): docker compose -f docker-compose.local.yml stop rabbitmq.
  Durante a queda um vídeo em revisão é reprovado. No modo local, também é feito um upload (no MiniStack
  o S3 cai junto com o broker). As transações gravam os eventos no outbox, que não consegue publicar.
  Quando o broker volta, os serviços reconectam sozinhos, sem reinício, e o outbox drena.

O que o roteiro verifica
  - a API continuou aceitando pedidos com o broker fora;
  - os eventos ficaram guardados no outbox durante a queda e foram publicados depois;
  - a compensação aconteceu depois da volta: cota devolvida e dono notificado;
  - no modo local, o vídeo enviado durante a queda seguiu a saga;
  - nenhum contêiner de aplicação foi reiniciado (reconexão automática).

Como conferir no sistema
  - Outbox durante a queda (o roteiro imprime):
      docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select type, created_at, published_at from outbox where published_at is null"
  - Logs de queda e drenagem: docker logs $(docker ps -q --filter ancestor=streamhub-ministack/video:dev) 2>&1 | Select-String "publish failed|connection lost"
  - Contêineres não reiniciam: docker ps (coluna STATUS continua "Up há X minutos").
  - Local (--local): a UI do RabbitMQ (http://localhost:15672) cai junto; ao voltar, a aba Connections reabre.

Uso
  python scripts/demo/f6_broker_down.py [--local]
"""
import time

from common import check, finish, info, new_user_id, step, wait_for
from environments import Local, from_args, run

DOWN_SECONDS = 30

env = from_args()
upload_while_down = isinstance(env, Local)


def start_times():
    containers = env.app_containers()
    output = run("docker", "inspect", "-f", "{{.Id}} {{.State.StartedAt}}", *containers).stdout

    return dict(line.split() for line in output.splitlines())


def pending_outbox():
    return int(env.sql("video", "SELECT count(*) FROM outbox WHERE published_at IS NULL"))


step("Preparação: um vídeo em revisão")
user = new_user_id()
video_id = None

# O modo local sorteia vírus em 10% dos casos: tenta de novo se o vídeo foi reprovado.

for attempt in range(3):
    candidate = env.upload(user, f"F6 broker fora {attempt + 1}")
    wait_for(lambda: env.video(candidate)["status"] not in ("PENDING_QUOTA", "SCANNING"), "fim do scan", 120)

    if env.video(candidate)["status"] == "IN_REVIEW":
        video_id = candidate
        break

if not video_id:
    raise SystemExit("nenhum vídeo chegou à revisão")

used_before = env.quota(user)["used"]
notifications_before = len(env.notifications(user))
info(f"videoId={video_id} em IN_REVIEW; cota used={used_before}")
started_before = start_times()
user2 = new_user_id()
video2 = None

step(f"Falha: broker fora do ar por {DOWN_SECONDS} s")
env.broker_down()

try:
    env.review(video_id, False, "reprovado com o broker fora")
    info(f"Revisão aceita com o broker fora: status={env.video(video_id)['status']}")

    if upload_while_down:
        video2 = env.upload(user2, "F6 upload com o broker fora")
        info(f"Upload aceito com o broker fora (202): videoId={video2}")

    pending = pending_outbox()

    step("Eventos guardados no outbox do video (não publicados)")
    env.show_sql("video", "SELECT type, created_at, published_at FROM outbox WHERE published_at IS NULL ORDER BY id")
    info(f"Aguardando {DOWN_SECONDS} s com o broker fora...")
    time.sleep(DOWN_SECONDS)
finally:
    step("Broker de volta")
    env.broker_up()

drained = wait_for(lambda: pending_outbox() == 0, "outbox drenado", 180)
compensated = wait_for(lambda: env.quota(user)["used"] == used_before - 1, "cota devolvida", 120)
notified = wait_for(lambda: len(env.notifications(user)) > notifications_before, "notificação do dono", 120)
resumed = not video2 or wait_for(lambda: env.video(video2)["status"] not in ("PENDING_QUOTA", "SCANNING"),
                                 "saga do vídeo enviado durante a queda", 180)
started_after = start_times()
restarted = [c[:12] for c, t in started_before.items() if started_after.get(c) != t]

step("Verificações")
check(pending >= (2 if video2 else 1), f"eventos ficaram no outbox durante a queda ({pending} pendentes)")
check(drained, "outbox drenado depois da volta do broker")
check(compensated, f"cota devolvida pelo VideoRejected publicado depois (used={env.quota(user)['used']})")
check(notified, "dono notificado da reprovação")

if video2:
    check(resumed, f"vídeo enviado durante a queda seguiu a saga ({env.video(video2)['status']})")

check(not restarted, f"nenhum contêiner de aplicação foi reiniciado {restarted or ''}")

step("Queda e reconexão nos logs")

for service in ("video", "scanner", "quota", "notification"):
    lines = [line for line in env.logs(service, "3m").splitlines()

             if any(word in line for word in ("connection lost", "publish failed", "recover", "consuming", "reconnect"))]

    for line in lines[-2:]:
        info(f"[{service}] {line[:160]}")

if video2:
    env.reject_test_videos(user2)

finish(env, "F6 broker fora do ar")
