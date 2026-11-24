"""F7: resposta tardia (timeout da saga).

O que acontece
  A saga passa a esperar só 3 s pelo antivírus (SCAN_TIMEOUT_SECONDS=3) e as réplicas do scanner ficam
  congeladas (docker pause), como uma dependência travada que ainda vai responder. O vídeo expira, é
  rejeitado com SCAN_TIMEOUT e a compensação roda. Depois o scanner é descongelado, analisa o vídeo e
  publica o resultado atrasado, que é descartado pela guarda de estado
  (UPDATE ... WHERE status = 'SCANNING') e não "ressuscita" o vídeo.

O que o roteiro verifica
  - vídeo REJECTED com motivo SCAN_TIMEOUT, cota devolvida, arquivo apagado e dono notificado;
  - o video registrou "late or duplicate scan result discarded" quando o resultado atrasado chegou;
  - o status continua REJECTED e o vídeo nunca passou por IN_REVIEW.

Como conferir no sistema
  - Scanner congelado: docker ps --filter ancestor=streamhub-ministack/scanner:dev (STATUS "Paused").
  - Logs do descarte: docker logs $(docker ps -q --filter ancestor=streamhub-ministack/video:dev) 2>&1 | Select-String "late or duplicate"
  - Linha do tempo (o roteiro imprime): SCANNING -> REJECTED, sem IN_REVIEW.
  - Local (--local): RabbitMQ http://localhost:15672 > Queues > video.events; o VideoScanned atrasado chega
    depois da expiração e é confirmado (ack) sem efeito.

Uso
  python scripts/demo/f7_late_response.py [--local]
"""
from common import check, finish, info, new_user_id, step, wait_for
from environments import from_args, run

env = from_args()

step("Preparação: a saga espera só 3 s pelo antivírus (SCAN_TIMEOUT_SECONDS=3)")
env.set_env("video", SCAN_TIMEOUT_SECONDS=3)
replicas = []

try:
    replicas = env.scanner_containers()

    step(f"Falha: scanner congelado (docker pause em {len(replicas)} réplicas); a resposta vai chegar atrasada")
    run("docker", "pause", *replicas)
    user = new_user_id()
    video_id = env.upload(user, "F7 resposta tardia")
    info(f"videoId={video_id}")

    wait_for(lambda: env.video(video_id)["status"] == "REJECTED", "expiração do scan", 30)
    video = env.video(video_id)
    info(f"Vídeo: status={video['status']} reason={video.get('reason')}")

    step("Scanner descongelado (docker unpause): o resultado do scan chega depois do prazo")
    run("docker", "unpause", *replicas)
    replicas = []
    late = wait_for(lambda: any(video_id in line and "late or duplicate scan result discarded" in line

                                for line in env.logs("video", "2m").splitlines()), "descarte do resultado tardio", 30)
    history = env.history(video_id)

    step("Verificações")
    check(video.get("reason") == "SCAN_TIMEOUT", f"vídeo REJECTED com motivo SCAN_TIMEOUT ({video.get('reason')})")
    check(wait_for(lambda: env.quota(user)["used"] == 0, "cota devolvida", 15), "cota devolvida (compensação)")
    check(not env.staged(video_id), "arquivo apagado da quarentena")
    check(wait_for(lambda: env.notifications(user), "notificação do dono", 15), "dono notificado")
    check(late, "resultado tardio do scanner descartado (late or duplicate scan result discarded)")
    check(env.video(video_id)["status"] == "REJECTED", "status continua REJECTED depois do resultado tardio")
    check("IN_REVIEW" not in history, "o vídeo nunca foi para a revisão")

    step("Linha do tempo da saga (banco video)")
    env.show_history(video_id)
finally:
    step("Desfazendo a falha: scanner descongelado e timeout de volta ao padrão")

    if replicas:
        run("docker", "unpause", *replicas, check=False)

    env.restore()

finish(env, "F7 resposta tardia")
