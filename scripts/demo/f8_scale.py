"""F8: escala horizontal (várias réplicas competindo na mesma fila).

O que acontece
  O scanner sobe para 3 réplicas e recebe 9 vídeos de uma vez:
  - MiniStack: desiredCount do service ECS = 3 (provision.py scale scanner 3);
  - Local (--local): docker compose -f docker-compose.local.yml up --scale scanner=3.
  Cada réplica pega uma mensagem por vez (prefetch 1 / MaxNumberOfMessages 1), então a carga se divide.
  Aguarda três scanners saudáveis antes da carga e restaura a configuração no fim. No MiniStack,
  a escala manual mantém um piso temporário para não disputar com a redução automática.
  A escala automática pela fila (controlador
  infra/ministack/scaler.py) aparece no teste de carga: python scripts/demo/load_test.py.

O que o roteiro verifica
  - os scans se dividiram entre as 3 réplicas (o id da réplica fica na linha do tempo do vídeo);
  - todos os vídeos chegaram a IN_REVIEW, cada um uma única vez (sem efeito duplicado).

Como conferir no sistema
  - Réplicas e fila ao vivo: python scripts/demo/monitor.py
  - MiniStack: aws --endpoint-url http://localhost:4566 ecs describe-services --cluster streamhub --services scanner
  - Local (--local): docker compose -f docker-compose.local.yml ps scanner; no RabbitMQ
    (http://localhost:15672 > Queues > scanner.scan-requested) a coluna Consumers mostra 3.
  - Scans por réplica (o roteiro imprime a tabela):
      select substring(note from '\\((.*)\\)') as replica, count(*) from video_history where status='IN_REVIEW' group by 1

Uso
  python scripts/demo/f8_scale.py [--local]
"""
from concurrent.futures import ThreadPoolExecutor

from common import check, finish, info, new_user_id, step, wait_for
from environments import from_args

VIDEOS = 9

env = from_args()

step("Escalando o scanner para 3 réplicas (sem vírus sorteado)")

try:
    env.set_env("scanner", SCANNER_INFECTED_RATE=0, SCANNER_FAIL_RATE=0,
                SCANNER_LATENCY_MS=2000, SCANNER_LATENCY_JITTER_MS=0)
    env.scale("scanner", 3)

    if not wait_for(lambda: len(env.scanner_containers()) >= 3 and env.healthy(), "três scanners saudáveis", 90):
        raise RuntimeError("F8: três consumidores saudáveis não disponíveis; carga não enviada")

    info(f"Réplicas rodando: {len(env.scanner_containers())}")
    user = new_user_id()

    step(f"Carga: {VIDEOS} vídeos enviados de uma vez")

    with ThreadPoolExecutor(max_workers=VIDEOS) as pool:
        ids = list(pool.map(lambda i: env.upload(user, f"F8 escala {i + 1}"), range(VIDEOS)))

    wait_for(lambda: not [i for i in ids if env.video(i)["status"] in ("PENDING_QUOTA", "SCANNING")], "fim dos scans", 60)
    id_list = ",".join(f"'{i}'" for i in ids)
    replica = r"substring(note FROM '\((.*)\)')"

    step("Scans por réplica (id da réplica gravado na linha do tempo)")
    env.show_sql("video", f"SELECT {replica} AS replica, count(*) AS scans FROM video_history "
                          f"WHERE status = 'IN_REVIEW' AND video_id IN ({id_list}) GROUP BY 1 ORDER BY 1")
    replicas_used = int(env.sql("video", f"SELECT count(DISTINCT {replica}) FROM video_history "
                                         f"WHERE status = 'IN_REVIEW' AND video_id IN ({id_list})"))
    in_review = int(env.sql("video", f"SELECT count(*) FROM videos WHERE status = 'IN_REVIEW' AND id IN ({id_list})"))
    duplicated = int(env.sql("video", "SELECT count(*) FROM (SELECT video_id FROM video_history WHERE status = 'IN_REVIEW' "
                                      f"AND video_id IN ({id_list}) GROUP BY 1 HAVING count(*) > 1) d"))

    step("Verificações")
    check(replicas_used >= 3, f"carga dividida entre as 3 réplicas ({replicas_used} réplicas fizeram scans)")
    check(in_review == VIDEOS, f"todos os {VIDEOS} vídeos chegaram a IN_REVIEW ({in_review})")
    check(duplicated == 0, f"nenhum vídeo com mais de uma transição para IN_REVIEW ({duplicated})")
    env.reject_test_videos(user)
finally:
    step("Restaurando réplicas e configuração anteriores")
    env.restore()

finish(env, "F8 escala horizontal")
