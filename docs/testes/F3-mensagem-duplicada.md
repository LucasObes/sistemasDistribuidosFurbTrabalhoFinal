# F3: mensagem duplicada

| | |
|---|---|
| **Cenário do enunciado** | Republicar a mesma mensagem (mesmo `messageId`) 5 vezes. Esperado: um único efeito |
| **Requisitos envolvidos** | R1 (entrega at-least-once com idempotência) |
| **Roteiro** | [`scripts/demo/f3_duplicates.py`](../../scripts/demo/f3_duplicates.py) |
| **Duração medida** | ~10 s no MiniStack |

## A ideia

Brokers garantem entrega "pelo menos uma vez": uma mensagem pode chegar repetida (reentrega após falha, retry do
produtor, redrive). O consumidor precisa ser **idempotente**: a segunda entrega do mesmo `messageId` não pode gerar
efeito. Para isso, cada consumidor tem um **inbox**, a tabela `processed_messages`, e grava o `messageId` nela
**na mesma transação** do efeito.

## Como a falha é provocada

O roteiro monta um envelope `VideoPublished` com um `messageId` fixo e o publica 5 vezes direto no broker, sem
passar pelo outbox, como se o broker tivesse reentregado:

- MiniStack: 5 `sns.publish` no tópico `streamhub-VideoPublished`;
- local: 5 publicações no exchange `events` com routing key `VideoPublished`.

O evento vai para o `notification` (que cria a notificação "seu vídeo foi publicado") e para o `quota` (que confirma
a reserva).

## O que acontece no sistema

```text
BEGIN
  INSERT INTO processed_messages(message_id) VALUES (...) ON CONFLICT DO NOTHING
  -- 0 linhas inseridas? já processada: log "duplicate <id> ignored" e COMMIT sem efeito
  INSERT INTO notifications ...
COMMIT  -- inbox e efeito juntos: ou os dois acontecem, ou nenhum
```

| Peça | Onde no código |
|---|---|
| Inbox em C# | `TryMarkProcessedAsync` em [Messaging.cs](../../services/libs/dotnet/StreamHub.Shared/Messaging.cs) |
| Handler do notification | `OnPublishedAsync` em [PostgresNotificationStore.cs](../../services/notification/PostgresNotificationStore.cs) |
| Handler do quota | `ConfirmAsync` em [PostgresQuotaStore.cs](../../services/quota/PostgresQuotaStore.cs) |
| Inbox em Go (video, importer) | `MarkProcessed` em [postgres.go](../../services/libs/go/postgres/postgres.go) |

Se o processo morrer depois do efeito e antes do ack, a reentrega encontra o `messageId` no inbox e é só
confirmada. Se morrer antes do commit, nada foi gravado e a reentrega aplica o efeito pela primeira vez.

## Como rodar

```powershell
python scripts/demo/f3_duplicates.py           # MiniStack
python scripts/demo/f3_duplicates.py --local   # RabbitMQ
```

## O que o roteiro confere

- As 5 cópias foram aceitas pelo broker.
- O inbox do `notification` tem uma única linha com esse `messageId`.
- O dono recebeu exatamente 1 notificação.
- Os logs do `notification` mostram `duplicate <messageId> ignored` nas outras 4 entregas.

## Como conferir no sistema

```powershell
# Inbox
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d notification -c "select * from processed_messages where message_id='<messageId>'"

# Entregas ignoradas
docker logs $(docker ps -q --filter ancestor=streamhub-ministack/notification:dev) 2>&1 | Select-String duplicate
```

- Notificações: http://localhost:18083/notifications?userId=<dono>.
- Local: http://localhost:15672 > Queues > `notification.events`, gráfico *Message rates* (5 entregas, 1 efeito).

## Como a falha é desfeita

Não há configuração para restaurar: as mensagens são publicadas uma vez e consumidas. A checagem de sobrevivência
confirma que as filas e o outbox estão vazios e que um upload novo completa a saga.

## Para a apresentação

- **Por que não deduplicar no broker?** O SQS FIFO e alguns plugins deduplicam, mas só numa janela de tempo e só
  na publicação. O inbox protege contra qualquer origem de duplicata e fica no mesmo banco do efeito.
- **E o `messageId` repetido por um produtor que republicou?** O outbox guarda o envelope pronto. Uma republicação
  reaproveita o mesmo `messageId`, então o inbox também a reconhece.
