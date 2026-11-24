# F6: broker fora do ar

| | |
|---|---|
| **Cenário do enunciado** | Parar o broker (ou o MiniStack) por 30 segundos. Esperado: serviços reconectam sozinhos, outbox drena, nenhuma mensagem perdida |
| **Requisitos envolvidos** | R6 (reconexão), outbox transacional |
| **Roteiro** | [`scripts/demo/f6_broker_down.py`](../../scripts/demo/f6_broker_down.py) |
| **Duração medida** | ~72 s no MiniStack (30 s são a própria queda exigida pelo enunciado) |

## A ideia

Se um serviço mudasse o banco e depois publicasse o evento direto no broker, uma queda entre as duas coisas perderia
o evento (estado novo, ninguém avisado). Com o **outbox**, o evento é gravado numa tabela **na mesma transação** da
mudança de estado. Um relay em segundo plano publica o que estiver pendente. Com o broker fora, o relay só falha e
tenta de novo; nada se perde. Ao mesmo tempo, os consumidores ficam em laço de reconexão e voltam sozinhos.

## Como a falha é provocada

1. **Preparação:** um vídeo chega a `IN_REVIEW` (a cota dele está reservada).
2. **Queda por 30 s:**
   - MiniStack: o contêiner do emulador é desconectado da rede `streamhub-ministack`
     (`docker network disconnect`). SNS/SQS somem para as tarefas ECS, que continuam rodando com o RDS.
   - Local: `docker compose -f docker-compose.local.yml stop rabbitmq`.
3. **Durante a queda:** o admin reprova o vídeo. No local, também é feito um upload novo. No MiniStack o S3 cai junto,
   então só a revisão acontece.
4. **Volta:** `docker network connect` / `start rabbitmq`.

Parar o contêiner do MiniStack removeria também as tarefas ECS e o PostgreSQL do RDS, o que equivale a derrubar a
região inteira. Por isso a F6 corta só a rede do emulador.

## O que acontece no sistema

```mermaid
sequenceDiagram
    participant A as admin
    participant V as video
    participant DB as RDS (banco video)
    participant B as SNS/SQS
    participant Q as quota
    A->>V: POST /videos/{id}/review (reprovado)
    V->>DB: BEGIN; status=REJECTED; INSERT outbox(VideoRejected); COMMIT
    V-->>A: resposta normal (a API continua funcionando)
    loop a cada 0,5 s durante a queda
        V-xB: relay tenta publicar: falha, "publish failed, will retry"
    end
    Note over B: broker volta
    V->>B: relay publica VideoRejected e marca published_at
    B->>Q: consumidor reconectado recebe: cota devolvida
```

| Peça | Onde no código |
|---|---|
| Outbox em Go | `Enqueue` e `RunOutboxRelay` em [postgres.go](../../services/libs/go/postgres/postgres.go) |
| Outbox em C# | [Messaging.cs](../../services/libs/dotnet/StreamHub.Shared/Messaging.cs), [OutboxRelay.cs](../../services/libs/dotnet/StreamHub.Shared/OutboxRelay.cs) |
| Reconexão SQS (prazo de 15 s por chamada) | [sqs.go](../../services/libs/go/messaging/sqs.go), [SqsBus.cs](../../services/libs/dotnet/StreamHub.Shared/SqsBus.cs) |
| Reconexão RabbitMQ | laço em [rabbitmq.go](../../services/libs/go/messaging/rabbitmq.go), `AutomaticRecoveryEnabled` em [RabbitMqBus.cs](../../services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs) |

O prazo por chamada AWS existe porque, sem ele, uma conexão keep-alive morta deixava a chamada pendurada para sempre
quando o emulador saía da rede.

## Como rodar

```powershell
python scripts/demo/f6_broker_down.py           # MiniStack
python scripts/demo/f6_broker_down.py --local   # RabbitMQ
```

## O que o roteiro confere

- A API aceitou a revisão (e, no local, o upload 202) com o broker fora.
- Os eventos ficaram no outbox durante a queda (o roteiro imprime as linhas pendentes).
- Depois da volta: o outbox drenou, a cota foi devolvida e o dono foi notificado.
- No local, o vídeo enviado durante a queda seguiu a saga.
- **Nenhum contêiner de aplicação reiniciou** (compara o `StartedAt` de cada um antes e depois).
- Imprime as últimas linhas de queda e reconexão dos logs de cada serviço.

## Como conferir no sistema

```powershell
# Outbox durante a queda
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select type, created_at, published_at from outbox where published_at is null"

# Logs de queda e drenagem
docker logs $(docker ps -q --filter ancestor=streamhub-ministack/video:dev) 2>&1 | Select-String "publish failed|connection lost"
```

- `docker ps`: a coluna STATUS continua "Up há X minutos" (não houve reinício).
- Local: a UI do RabbitMQ (http://localhost:15672) cai junto; ao voltar, a aba *Connections* mostra os serviços
  reconectados.

## Como a falha é desfeita

A volta do broker fica num `finally`: mesmo que o roteiro seja interrompido, a rede (ou o RabbitMQ) é restaurada.
Depois roda a checagem de sobrevivência.

## Para a apresentação

- **Por que demora ~72 s?** 30 s são a queda pedida no enunciado; o resto é preparar o vídeo em revisão e esperar a
  reconexão e a drenagem.
- **"Nenhuma mensagem perdida":** o que estava no outbox é publicado depois; o que estava nas filas SQS fica
  guardado no emulador; no RabbitMQ, as quorum queues são persistentes.
- **E se o professor pedir para parar o MiniStack inteiro?** É a queda da "região": `docker compose up -d` recria as
  tarefas, o RDS volta do volume com os dados e o outbox drena o que ficou pendente.
