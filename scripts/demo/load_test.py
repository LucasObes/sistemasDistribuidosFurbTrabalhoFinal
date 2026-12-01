"""Teste de carga: envia uploads num ritmo fixo e mostra a fila, as réplicas e a saga ao vivo.

O que acontece
  - Um laço envia N uploads por segundo durante D segundos (arquivos pequenos, no máximo 10 por usuário
    de teste para a cota nunca barrar).
  - Uma thread acompanha os vídeos até o fim da saga e reprova os que chegam à revisão (limpeza).
  - A cada 3 s o painel mostra envios, latência HTTP, status, fila do scanner e réplicas.
  - No MiniStack, depois das sagas, continua o painel até o controlador reduzir o scanner de volta a 2
    (60 s seguidos de fila vazia; pule com --skip-scale-in).
  - No fim imprime o resumo: vazão, latências p50/p95, pico da fila e de réplicas.

Bom para mostrar
  - o upload responde 202 rápido mesmo com o scanner atrasado (o trabalho vai para a fila);
  - a fila scanner.scan-requested cresce e as réplicas dão conta;
  - autoescala: o controlador do MiniStack sobe o scanner de 2 até 6 tarefas no ECS e volta a 2 após 60 s
    de fila vazia. No modo --local não há autoescala: as réplicas são fixas;
  - com SCANNER_LATENCY_MS/SCANNER_LATENCY_JITTER_MS maiores, a fila cresce mais rápido
    (python scripts/demo/set_env.py scanner SCANNER_LATENCY_MS=6000).

Como conferir no sistema
  - Filas, réplicas e CPU: python scripts/demo/monitor.py --cpu
  - Decisões do controlador de escala: docker compose logs -f autoscaler
  - Local (--local): RabbitMQ http://localhost:15672 > Queues > scanner.scan-requested (gráfico de taxa)

Uso
  python scripts/demo/load_test.py [--local] [--rate 3] [--duration 60] [--skip-scale-in]
"""
import argparse
import statistics
import sys
import threading
import time
from collections import Counter
from concurrent.futures import ThreadPoolExecutor

from common import GREEN, RED, RESET, info, new_user_id, step
from environments import from_args

parser = argparse.ArgumentParser()
parser.add_argument("--local", action="store_true", help="modo RabbitMQ (padrão: MiniStack)")
parser.add_argument("--rate", type=float, default=3, help="uploads por segundo")
parser.add_argument("--duration", type=int, default=60, help="segundos enviando")
parser.add_argument("--skip-scale-in", action="store_true", help="não espera o scanner voltar ao mínimo")
args = parser.parse_args()
env = from_args()

TERMINAL = ("IN_REVIEW", "REJECTED", "REJECTED_QUOTA", "PUBLISHED")
lock = threading.Lock()
http_ms = []            # latência de cada POST /videos
pipeline_s = []         # do envio até o fim do scan
errors = Counter()
sent_at = {}            # videoId -> instante do envio
finished = {}           # videoId -> status final
users = []
MIN_REPLICAS = 2
peak = {"queue": 0, "replicas": 0}

replicas_now = [0]

sending = True


def send(number):
    user = users[number // 10]
    started = time.monotonic()

    try:
        status, body = env.send_upload(user, f"carga {number + 1}")
    except Exception as error:
        status, body = type(error).__name__, None

    with lock:
        if status == 202:
            http_ms.append((time.monotonic() - started) * 1000)
            sent_at[body["id"]] = started
        else:
            errors[status] += 1


def follow():
    """Acompanha os vídeos dos usuários de teste e reprova os que chegam à revisão."""

    while sending or len(finished) < len(sent_at):
        for user in list(users):
            try:
                videos = env.videos(user)
            except Exception:
                continue

            for video in videos:
                video_id, status = video["id"], video["status"]

                if status not in TERMINAL or video_id in finished or video_id not in sent_at:
                    continue

                with lock:
                    finished[video_id] = status if status != "REJECTED" else f"REJECTED/{video.get('reason')}"
                    pipeline_s.append(time.monotonic() - sent_at[video_id])

                if status == "IN_REVIEW":
                    try:
                        env.review(video_id, False, "teste de carga")
                    except Exception:
                        pass

        time.sleep(1)


def percentile(values, p):
    return statistics.quantiles(values, n=100)[p - 1] if len(values) >= 2 else (values[0] if values else 0)


def panel(elapsed):
    try:
        ready, in_flight = env.queue("scanner.scan-requested")
        dead = sum(env.queue("scanner.scan-requested.dlq"))
        replicas = len(env.scanner_containers())
    except Exception:
        ready = in_flight = dead = replicas = -1

    peak["queue"] = max(peak["queue"], ready + in_flight)
    peak["replicas"] = max(peak["replicas"], replicas)
    replicas_now[0] = replicas

    with lock:
        accepted, failed = len(sent_at), sum(errors.values())
        p95 = percentile(http_ms, 95)
        statuses = dict(Counter(finished.values()))

    info(f"{elapsed:4.0f}s  enviados={accepted + failed} 202={accepted} erros={failed} http_p95={p95:.0f}ms | "
         f"fila scanner: prontas={ready} em_processo={in_flight} dlq={dead} | réplicas={replicas} | "
         f"concluídos={sum(statuses.values())} {statuses}")


if args.local:
    info("Modo local: o scanner tem réplicas fixas (sem autoescala); a fila cresce quando a carga passa da")
    info("capacidade. Para ver a autoescala 2 > 6 > 2, rode sem --local (MiniStack).")
else:
    replicas = len(env.scanner_containers())

    if replicas > MIN_REPLICAS:
        info(f"O scanner ainda está com {replicas} réplicas de uma carga anterior: o controlador só reduz para")
        info(f"{MIN_REPLICAS} depois de 60 s seguidos de fila vazia.")

step(f"Carga: {args.rate}/s durante {args.duration} s ({int(args.rate * args.duration)} uploads)")
started = time.monotonic()
follower = threading.Thread(target=follow, daemon=True)
follower.start()
next_panel = 0
total = int(args.rate * args.duration)
users.extend(new_user_id() for _ in range((total + 9) // 10))

with ThreadPoolExecutor(max_workers=16) as pool:
    for number in range(total):
        # Ritmo fixo: o envio número n sai no instante n / rate.
        time.sleep(max(0, started + number / args.rate - time.monotonic()))
        pool.submit(send, number)

        if time.monotonic() - started >= next_panel:
            panel(time.monotonic() - started)
            next_panel += 3

sending = False
send_seconds = time.monotonic() - started

step("Envio terminado: aguardando o fim das sagas (até 180 s)")
deadline = time.monotonic() + 180

while len(finished) < len(sent_at) and time.monotonic() < deadline:
    panel(time.monotonic() - started)
    time.sleep(3)

panel(time.monotonic() - started)

if not args.local and not args.skip_scale_in and replicas_now[0] > MIN_REPLICAS:
    step(f"Aguardando o controlador reduzir o scanner para {MIN_REPLICAS} réplicas (60 s de fila vazia; até 180 s)")
    deadline = time.monotonic() + 180

    while replicas_now[0] > MIN_REPLICAS and time.monotonic() < deadline:
        time.sleep(5)
        panel(time.monotonic() - started)

step("Resumo")
info(f"uploads aceitos: {len(sent_at)} de {total} ({len(sent_at) / send_seconds:.1f}/s); erros HTTP: {dict(errors) or 0}")
info(f"latência do POST /videos: p50={percentile(http_ms, 50):.0f} ms  p95={percentile(http_ms, 95):.0f} ms")
info(f"envio até fim do scan: p50={percentile(pipeline_s, 50):.1f} s  p95={percentile(pipeline_s, 95):.1f} s")
info(f"pico da fila do scanner: {peak['queue']} mensagens; réplicas: pico {peak['replicas']}, no fim {replicas_now[0]}")
info(f"status finais: {dict(Counter(finished.values()))}")
ok = not errors and len(finished) == len(sent_at)
print(f"\n{GREEN if ok else RED}teste de carga: {'todas as sagas concluídas' if ok else 'houve erros ou sagas sem fim'}{RESET}")
sys.exit(0 if ok else 1)
