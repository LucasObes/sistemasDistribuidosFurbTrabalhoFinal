"""F1: compensação da saga.

O que acontece
  O antivírus passa a falhar em 100% das análises (SCANNER_FAIL_RATE=1). Quando o scan falha, o vídeo
  já tinha reservado cota. A saga (services/video/saga.go) precisa desfazer o que fez: devolver a cota,
  apagar o arquivo da quarentena e avisar o dono.

O que o roteiro verifica
  - o vídeo termina REJECTED com motivo SCAN_ERROR e nunca chega à revisão;
  - a cota foi reservada (passo SCANNING) e depois devolvida (used=0);
  - o arquivo saiu da quarentena (volume local ou bucket S3 "staging");
  - o dono recebeu uma notificação.

Como conferir no sistema (MiniStack; no modo local, portas 808x e docker compose -f docker-compose.local.yml)
  - Linha do tempo da saga (o roteiro imprime no fim):
      docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select status, note from video_history where video_id='<id>' order by id"
  - Cota do usuário: http://localhost:18082/quotas/<usuário> (used volta a 0)
  - Notificações: http://localhost:18083/notifications?userId=<usuário>
  - Quarentena vazia: aws --endpoint-url http://localhost:4566 s3 ls s3://staging/
  - Logs do scanner com o erro: docker logs $(docker ps -q --filter ancestor=streamhub-ministack/scanner:dev) 2>&1 | Select-String <id>

Uso
  python scripts/demo/f1_compensation.py [--local]
"""
from common import check, finish, info, new_user_id, step, wait_for
from environments import from_args

env = from_args()

step("Falha: antivírus falhando em 100% das análises (SCANNER_FAIL_RATE=1)")
env.set_env("scanner", SCANNER_FAIL_RATE=1)

try:
    user = new_user_id()
    step(f"Upload do usuário {user}")
    video_id = env.upload(user, "F1 compensação")
    info(f"videoId={video_id} (resposta 202; o resto acontece por mensagens)")

    wait_for(lambda: env.video(video_id)["status"] == "REJECTED", "rejeição pela falha do antivírus", 120)
    wait_for(lambda: env.quota(user)["used"] == 0 and env.notifications(user), "cota devolvida e dono notificado", 60)
    video = env.video(video_id)
    history = env.history(video_id)

    step("Verificações")
    check(video["status"] == "REJECTED" and video.get("reason") == "SCAN_ERROR",
          f"vídeo REJECTED com motivo SCAN_ERROR ({video['status']}/{video.get('reason')})")
    check("SCANNING" in history, "a cota foi reservada antes da falha (passo SCANNING na linha do tempo)")
    check("IN_REVIEW" not in history, "o vídeo nunca chegou à revisão")
    check(env.quota(user)["used"] == 0, "cota devolvida (used=0)")
    check(len(env.notifications(user)) == 1, "dono recebeu uma notificação da rejeição")
    check(not env.staged(video_id), "arquivo apagado da quarentena")

    step("Linha do tempo da saga (banco video)")
    env.show_history(video_id)
finally:
    step("Desfazendo a falha: antivírus volta ao normal")
    env.restore()

finish(env, "F1 compensação")
