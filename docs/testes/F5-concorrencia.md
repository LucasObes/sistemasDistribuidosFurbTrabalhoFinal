# F5: corrida pelo recurso escasso

| | |
|---|---|
| **Cenário do enunciado** | 100 requisições simultâneas para 10 unidades. Esperado: exatamente 10 sucessos; as outras 90 recusadas ou compensadas |
| **Requisitos envolvidos** | R2 (controle de concorrência), R3 (API assíncrona) |
| **Roteiro** | [`scripts/demo/f5_concurrency.py`](../../scripts/demo/f5_concurrency.py) |
| **Duração medida** | ~21 s no MiniStack |

## A ideia

O recurso escasso do StreamHub é a **cota de vídeos**: cada usuário pode ter até 10 vídeos (padrão de
`QUOTA_LIMIT`) entre quarentena e publicados. Com 100 uploads ao mesmo tempo, os pedidos de reserva chegam juntos
ao `quota`, e ele precisa "vender" exatamente 10 vagas, nunca a mesma vaga duas vezes.

## Como a falha é provocada

1. O roteiro zera `SCANNER_INFECTED_RATE`: um vídeo reprovado por vírus devolveria a cota e abriria uma 11ª vaga,
   o que confundiria a contagem.
2. Um usuário novo dispara **100 uploads simultâneos** (100 threads, `POST /videos` com arquivos de 64 KB).

## O que acontece no sistema

1. O `video` responde **202** a todos (R3): cada vídeo entra em `PENDING_QUOTA` e um `QuotaRequested` vai para o
   outbox na mesma transação.
2. O `quota` consome os 100 pedidos. A reserva é uma única instrução atômica:

   ```sql
   UPDATE quotas SET used = used + 1
    WHERE user_id = @UserId AND used < quota_limit
   RETURNING used
   ```

   O `UPDATE` trava a linha do usuário: pedidos concorrentes esperam um pelo outro e reavaliam `used < quota_limit`
   depois do commit anterior. O 11º não encontra linha para atualizar e recebe `QuotaRejected`.
3. O `video` move 10 vídeos para `SCANNING` (`QuotaReserved`) e 90 para `REJECTED_QUOTA` (`QuotaRejected`).
   Os 90 são **recusados**: nunca chegaram a reservar, então não há o que compensar.

| Peça | Onde no código |
|---|---|
| Reserva atômica | `ReserveAsync` em [PostgresQuotaStore.cs](../../services/quota/PostgresQuotaStore.cs) |
| Upload 202 | `upload` em [video/api.go](../../services/video/api.go) |
| Reação da saga | `onQuotaReserved` / `onQuotaRejected` em [video/saga.go](../../services/video/saga.go) |

Não há lock em memória: a coordenação fica no PostgreSQL, então vale para qualquer número de réplicas do `quota`.

## Como rodar

```powershell
python scripts/demo/f5_concurrency.py           # MiniStack
python scripts/demo/f5_concurrency.py --local   # RabbitMQ
```

## O que o roteiro confere

- Os 100 uploads responderam 202.
- Exatamente 10 vídeos passaram por `SCANNING` (reservaram cota).
- 90 vídeos terminaram em `REJECTED_QUOTA`.
- `used` é igual ao limite (10), nunca maior.
- Imprime a linha do usuário no banco `quota` com a contagem de `reservations`.

## Como conferir no sistema

```powershell
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d quota -c "select * from quotas where user_id=<usuário>"
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d quota -c "select count(*) from reservations where user_id=<usuário>"
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select status, count(*) from videos where owner_id=<usuário> group by 1"
```

- Fila durante o pico: `python scripts/demo/monitor.py` (`quota-events`).
- CPU durante o pico: `python scripts/demo/monitor.py --cpu` ou `docker stats`.

## Como a falha é desfeita

Os 10 vídeos que chegaram à revisão são reprovados, o que devolve a cota. No `finally`, o antivírus volta ao padrão.
Depois roda a checagem de sobrevivência.

## Para a apresentação

- **Por que não `SELECT` e depois `UPDATE`?** Entre a leitura e a escrita, outro pedido leria o mesmo valor e as
  duas reservas passariam (venda dupla). O `UPDATE ... WHERE used < quota_limit` lê e escreve na mesma operação.
- **E se o mesmo `QuotaRequested` chegar duas vezes?** O inbox (F3) descarta a segunda entrega na mesma transação
  da reserva.
