"""F5: concorrência pelo recurso escasso (cota).

O que acontece
  O mesmo usuário dispara 100 uploads ao mesmo tempo, com cota de 10 vídeos. Os pedidos de reserva chegam
  juntos ao serviço quota, que precisa vender exatamente 10 vagas, sem vender a mesma vaga duas vezes.
  O quota faz a reserva com UPDATE condicional (used < limit) dentro de uma transação.
  O vírus sorteado fica desligado: um vídeo reprovado devolveria a cota e abriria outra vaga.

O que o roteiro verifica
  - os 100 uploads responderam 202 (aceitos de forma assíncrona);
  - exatamente 10 vídeos reservaram cota e 90 terminaram em REJECTED_QUOTA;
  - a cota usada é igual ao limite, nunca maior.

Como conferir no sistema
  - Banco quota:
      docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d quota -c "select * from quotas where user_id=<usuário>"
      docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d quota -c "select count(*) from reservations where user_id=<usuário>"
  - Fila durante o pico: python scripts/demo/monitor.py (quota-events)
  - CPU dos serviços durante o pico: docker stats (ou monitor.py --cpu)

Uso
  python scripts/demo/f5_concurrency.py [--local]
"""
from collections import Counter
from concurrent.futures import ThreadPoolExecutor

from common import check, finish, info, new_user_id, step, wait_for
from environments import from_args

UPLOADS = 100

env = from_args()

step("Preparação: desligando o vírus sorteado no scanner")
env.set_env("scanner", SCANNER_INFECTED_RATE=0)

try:
    user = new_user_id()
    step(f"Falha: {UPLOADS} uploads simultâneos do usuário {user}")
    content = bytes(64 * 1024)

    with ThreadPoolExecutor(max_workers=UPLOADS) as pool:
        codes = list(pool.map(lambda i: env.send_upload(user, f"F5 {i}", content, timeout=120)[0], range(UPLOADS)))

    info(f"Respostas HTTP: {dict(Counter(codes))}")

    wait_for(lambda: not [v for v in env.videos(user) if v["status"] in ("PENDING_QUOTA", "SCANNING")],
             "fim da saga dos uploads", 300)
    videos = env.videos(user)
    quota = env.quota(user)
    statuses = Counter(v["status"] for v in videos)
    info(f"Status dos vídeos: {dict(statuses)}")
    reserved = int(env.sql("video", "SELECT count(DISTINCT h.video_id) FROM video_history h JOIN videos v ON v.id = h.video_id "
                                    f"WHERE v.owner_id = {user} AND h.status = 'SCANNING'"))
    limit = int(quota["limit"])

    step("Verificações")
    check(codes.count(202) == UPLOADS, f"todos os {UPLOADS} uploads responderam 202 ({codes.count(202)})")
    check(reserved == limit, f"exatamente {limit} vídeos reservaram cota ({reserved})")
    check(statuses["REJECTED_QUOTA"] == UPLOADS - limit, f"{UPLOADS - limit} vídeos terminaram em REJECTED_QUOTA ({statuses['REJECTED_QUOTA']})")
    check(int(quota["used"]) == limit, f"cota usada igual ao limite, sem venda dupla (used={quota['used']}, limit={limit})")

    step("Banco quota")
    env.show_sql("quota", f"SELECT user_id, used, quota_limit, (SELECT count(*) FROM reservations r WHERE r.user_id = q.user_id) AS reservas "
                          f"FROM quotas q WHERE user_id = {user}")
    env.reject_test_videos(user)
    info("Limpeza: os vídeos de teste em revisão foram reprovados (cota devolvida).")
finally:
    step("Desfazendo a preparação")
    env.restore()

finish(env, "F5 concorrência na cota")
