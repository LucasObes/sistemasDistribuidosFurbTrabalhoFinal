# F1: compensação da saga

| | |
|---|---|
| **Cenário do enunciado** | Taxa de falha da dependência em 100%. Esperado: passos anteriores desfeitos, recurso liberado, cliente notificado |
| **Requisitos envolvidos** | Transação distribuída com compensação, R5 (dependência instável) |
| **Roteiro** | [`scripts/demo/f1_compensation.py`](../../scripts/demo/f1_compensation.py) |
| **Duração medida** | ~36 s no MiniStack |

## A ideia

Um upload atravessa três serviços: o `video` guarda o arquivo na quarentena, o `quota` reserva uma vaga e o
`scanner` analisa o arquivo. Quando o antivírus falha, o upload precisa ser desfeito por completo: devolver a vaga,
apagar o arquivo e avisar o dono. Como cada passo foi confirmado em um banco diferente, não existe um "rollback"
único. A saga roda **ações de compensação**.

## Como a falha é provocada

O roteiro liga `SCANNER_FAIL_RATE=1` no scanner (o decorator `Unstable` passa a devolver erro em toda análise) e
envia um vídeo.

- MiniStack: nova revisão da task definition do service ECS `scanner` (deploy contínuo, sem derrubar o resto).
- Local: `docker compose -f docker-compose.local.yml up -d scanner` com a variável trocada.

## O que acontece no sistema

```mermaid
sequenceDiagram
    participant V as video (saga)
    participant Q as quota
    participant S as scanner
    participant N as notification
    V->>Q: QuotaRequested
    Q->>V: QuotaReserved (used = 1)
    V->>S: ScanRequested
    S-->>V: VideoScanned result=ERROR (falha simulada)
    Note over V: SCANNING → REJECTED (SCAN_ERROR)<br/>apaga o arquivo do staging
    V->>Q: VideoRejected → devolve a cota (used = 0)
    V->>N: VideoRejected → notifica o dono
```

| Passo | Onde no código |
|---|---|
| Falha simulada | `Unstable` em [engines.go](../../services/scanner/engine/engines.go) |
| Erro vira resultado `ERROR` (fail-closed) | [scanner/worker.go](../../services/scanner/worker.go) |
| Transição e compensação | `onVideoScanned` e `reject` em [video/saga.go](../../services/video/saga.go) |
| Devolução da cota | `ReleaseAsync` em [PostgresQuotaStore.cs](../../services/quota/PostgresQuotaStore.cs) |
| Notificação ao dono | `OnRejectedAsync` em [PostgresNotificationStore.cs](../../services/notification/PostgresNotificationStore.cs) |

A devolução da cota apaga a linha de `reservations` antes de decrementar. Por isso, um `VideoRejected` repetido
nunca devolve a vaga duas vezes.

## Como rodar

```powershell
python scripts/demo/f1_compensation.py           # MiniStack (padrão)
python scripts/demo/f1_compensation.py --local   # stack RabbitMQ
```

## O que o roteiro confere

- O vídeo termina `REJECTED` com motivo `SCAN_ERROR` e nunca passa por `IN_REVIEW`.
- A cota chegou a ser reservada (passo `SCANNING`) e voltou a `used=0`.
- O arquivo saiu da quarentena (bucket S3 `staging` ou volume local).
- O dono recebeu uma notificação.
- No fim, imprime a linha do tempo da saga (`video_history`).

## Como conferir no sistema

```powershell
# Linha do tempo da saga
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select status, note from video_history where video_id='<id>' order by id"

# Logs do scanner com o erro simulado
docker logs $(docker ps -q --filter ancestor=streamhub-ministack/scanner:dev) 2>&1 | Select-String <id>

# Quarentena vazia (opcional, requer AWS CLI)
aws --endpoint-url http://localhost:4566 s3 ls s3://staging/
```

- Cota: http://localhost:18082/quotas/<usuário> (`used` volta a 0).
- Notificações: http://localhost:18083/notifications?userId=<usuário>.
- No modo local, as portas são 808x e o banco fica em `docker compose -f docker-compose.local.yml exec postgres psql ...`.

## Como a falha é desfeita

Num bloco `finally`, o scanner volta para `SCANNER_FAIL_RATE=0`. Em seguida, a checagem de sobrevivência confirma
que os serviços estão saudáveis, as filas e o outbox estão vazios e um upload novo completa a saga.

## Para a apresentação

- **Por que orquestração e não coreografia?** Um único serviço (`video`) conhece a sequência e decide a
  compensação. É mais fácil de ler e de depurar: a linha do tempo inteira fica em `video_history`.
- **E se o storage estiver fora na hora de apagar o arquivo?** A exclusão tem prazo de 10 s e é best-effort: a
  rejeição e a devolução da cota não ficam presas a ela.
