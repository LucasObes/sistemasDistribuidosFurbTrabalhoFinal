# F4: mensagem venenosa (poison message)

| | |
|---|---|
| **Cenário do enunciado** | Publicar payload inválido. Esperado: N tentativas, depois DLQ; as demais mensagens seguem normalmente |
| **Requisitos envolvidos** | Contratos explícitos, R1 (a mensagem só é confirmada após o efeito) |
| **Roteiro** | [`scripts/demo/f4_poison.py`](../../scripts/demo/f4_poison.py) |
| **Duração medida** | ~21 s no MiniStack |

## A ideia

Uma mensagem que nunca vai ser processada (payload inválido, corpo corrompido) não pode travar a fila nem ser
retentada para sempre. Depois de um número limitado de tentativas ela vai para uma **fila de mensagens mortas
(DLQ)**, onde fica guardada para análise, e a fila principal segue.

## Como a falha é provocada

O roteiro publica, direto no broker, duas mensagens no tópico/routing key `VideoPublished`:

1. um envelope válido cujo payload não tem `videoId` nem `ownerId` (falha no `Validate()` do contrato);
2. um corpo que nem é JSON (`isto não é json {{{`).

As duas chegam ao `notification` e ao `quota`. Logo depois, publica um `VideoPublished` válido para provar que a fila
não travou.

## O que acontece no sistema

| Broker | Tentativas | Destino |
|---|---|---|
| SQS (MiniStack) | Na falha, o consumidor encurta a visibilidade para 3 s (`ChangeMessageVisibility`); a fila conta os recebimentos | `maxReceiveCount: 4` → `notification-events-dlq` e `quota-events-dlq` |
| RabbitMQ (local) | O consumidor faz `basic.reject(requeue)`; a quorum queue conta as entregas | `x-delivery-limit: 3` → exchange `dlx` → `notification.events.dlq` e `quota.events.dlq` |

No RabbitMQ 4.3, `nack` não conta para o limite de entregas; por isso o código usa `reject`.

| Peça | Onde no código |
|---|---|
| Consumidor SQS em C# (log `attempt=`) | [SqsBus.cs](../../services/libs/dotnet/StreamHub.Shared/SqsBus.cs) |
| Consumidor RabbitMQ em C# | [RabbitMqBus.cs](../../services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs) |
| Equivalentes em Go | [sqs.go](../../services/libs/go/messaging/sqs.go), [rabbitmq.go](../../services/libs/go/messaging/rabbitmq.go) (`ErrInvalidPayload`) |
| Validação dos contratos | [Contracts.cs](../../services/libs/dotnet/StreamHub.Shared/Contracts.cs), [events.go](../../services/libs/go/contracts/events.go) |
| Topologia das DLQs | [provision.py](../../infra/ministack/provision.py), [definitions.json](../../infra/rabbitmq/definitions.json) |

A venenosa não bloqueia as outras: entre uma tentativa e outra, a fila continua entregando as demais mensagens (no
SQS, ela fica invisível durante os 3 s de espera).

## Como rodar

```powershell
python scripts/demo/f4_poison.py           # MiniStack
python scripts/demo/f4_poison.py --local   # RabbitMQ
```

## O que o roteiro confere

- `notification.events.dlq` e `quota.events.dlq` receberam +2 mensagens cada.
- As filas principais ficaram vazias (nada preso).
- O `notification` tentou a mensagem inválida mais de uma vez antes de desistir (logs `attempt=`).
- A mensagem válida publicada depois virou notificação.

## Como conferir no sistema

```powershell
# DLQs ganham +2 (deixe num segundo terminal)
python scripts/demo/monitor.py

# Tentativas
docker logs $(docker ps -q --filter ancestor=streamhub-ministack/notification:dev) 2>&1 | Select-String attempt=

# Corpo das mensagens mortas (opcional, requer AWS CLI)
aws --endpoint-url http://localhost:4566 sqs receive-message --queue-url http://localhost:4566/000000000000/notification-events-dlq
```

- Local: http://localhost:15672 > Queues > filas `*.dlq` > *Get messages*.

## Como a falha é desfeita

As mensagens ficam na DLQ de propósito, como evidência. A checagem de sobrevivência confirma que as filas
principais e o outbox estão vazios e que um upload novo completa a saga.

## Para a apresentação

- **Por que 3 (RabbitMQ) e 4 (SQS)?** São a mesma ideia com contagens diferentes: o RabbitMQ conta as
  *reentregas* após a primeira, o SQS conta os *recebimentos*. Nos dois casos são 4 tentativas no total.
- **O que fazer com a DLQ?** Investigar o corpo, corrigir o produtor e, se for o caso, reenviar (redrive).
