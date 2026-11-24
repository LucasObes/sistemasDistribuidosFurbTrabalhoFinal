"""F2: serviço morre no meio do processamento.

O que acontece
  O roteiro acompanha os logs das réplicas do scanner (docker logs -f). Assim que uma delas registra
  "msg=scanning" para o vídeo enviado, ela é morta com "docker kill" no meio da análise (que leva de
  0,5 a 3,5 s). A réplica não chega a confirmar (ack) a mensagem.
  - RabbitMQ: a mensagem sem ack volta na hora para a fila.
  - SQS: a mensagem reaparece quando o tempo de visibilidade (10 s) expira.
  Outra réplica pega a mensagem e termina o trabalho.

O que o roteiro verifica
  - a réplica que começou o scan está morta;
  - o vídeo chegou a IN_REVIEW uma única vez (o efeito não foi duplicado);
  - quem concluiu foi outra réplica (o id da réplica fica gravado na linha do tempo).

Como conferir no sistema
  - python scripts/demo/monitor.py: a mensagem fica "em processamento" na scanner-scan-requested até a
    visibilidade expirar e depois volta para "prontas".
  - Réplicas: docker ps --filter ancestor=streamhub-ministack/scanner:dev (o ECS repõe a tarefa morta).
  - Local (--local): RabbitMQ http://localhost:15672 > Queues > scanner.scan-requested; a mensagem fica em
    "Unacked" durante o scan e volta para "Ready" no instante do kill.
  - Linha do tempo com o id da réplica que concluiu: o roteiro imprime a tabela video_history.

Uso
  python scripts/demo/f2_kill_consumer.py [--local]
"""
import queue
import subprocess
import threading
import time

from common import check, finish, info, new_user_id, step, wait_for
from environments import Local, from_args, run

env = from_args()


def follow_logs(replicas):
    """docker logs -f de cada réplica; cada linha nova chega na fila como (réplica, linha)."""
    lines = queue.Queue()
    followers = []

    for replica in replicas:
        follower = subprocess.Popen(["docker", "logs", "-f", "--tail", "0", replica], stdout=subprocess.PIPE,
                                    stderr=subprocess.STDOUT, text=True, encoding="utf-8", errors="replace")
        followers.append(follower)
        threading.Thread(target=lambda r=replica, f=follower: [lines.put((r, line)) for line in f.stdout],
                         daemon=True).start()

    time.sleep(1)  # tempo para o docker logs -f conectar antes do upload

    return lines, followers


def kill_during_scan(user, attempt):
    """Envia um vídeo e mata a réplica que começar a analisá-lo. Devolve (videoId, réplica morta)."""
    replicas = env.scanner_containers()
    lines, followers = follow_logs(replicas)

    try:
        video_id = env.upload(user, f"F2 consumidor morto {attempt}")
        info(f"videoId={video_id}; réplicas: {', '.join(r[:12] for r in replicas)}")
        deadline = time.monotonic() + 30

        while True:
            replica, line = lines.get(timeout=max(0.1, deadline - time.monotonic()))

            if "msg=scanning" in line and video_id in line:
                break

        step(f"Falha: a réplica {replica[:12]} começou o scan; docker kill no meio do processamento")
        run("docker", "kill", replica)

        return video_id, replica
    finally:
        for follower in followers:
            follower.kill()


step("Preparação: nenhum vírus sorteado (no MiniStack o antivírus já não sorteia)")
env.set_env("scanner", SCANNER_INFECTED_RATE=0)

try:
    user = new_user_id()

    for attempt in range(1, 4):
        video_id, victim = kill_during_scan(user, attempt)
        info("Aguardando a mensagem voltar para a fila e outra réplica concluir...")
        wait_for(lambda: env.video(video_id)["status"] != "SCANNING", "scan concluído por outra réplica", 30)
        finisher = env.sql("video", f"SELECT note FROM video_history WHERE video_id = '{video_id}' AND status = 'IN_REVIEW'")

        if victim[:12] not in finisher:
            break

        # Análise de 0,5 s pode terminar antes do kill chegar: repõe a réplica e tenta com outro vídeo.

        info("A réplica concluiu o scan antes do kill; tentando de novo")

        if isinstance(env, Local):
            env.up("scanner")

        wait_for(lambda: len(env.scanner_containers()) >= env.scanner_expected(), "réplica reposta", 30)

    video = env.video(video_id)
    history = env.history(video_id)
    running = run("docker", "inspect", "-f", "{{.State.Running}}", victim, check=False).stdout.strip()

    step("Verificações")
    check(running != "true", f"réplica {victim[:12]} está morta")
    check(video["status"] == "IN_REVIEW", f"vídeo chegou a IN_REVIEW ({video['status']})")
    check(history.count("IN_REVIEW") == 1, "uma única transição para IN_REVIEW (efeito aplicado uma vez)")
    check(bool(finisher) and victim[:12] not in finisher, f"scan concluído por outra réplica: {finisher}")

    step("Linha do tempo da saga (banco video)")
    env.show_history(video_id)
    env.reject_test_videos(user)
finally:
    step("Desfazendo a falha: scanner volta ao normal (a réplica morta é recriada)")
    env.restore()

finish(env, "F2 serviço morre no meio")
