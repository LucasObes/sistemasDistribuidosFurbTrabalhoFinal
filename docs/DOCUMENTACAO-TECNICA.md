# StreamHub: documentação técnica

Trabalho final de Sistemas Distribuídos (FURB), apresentação em 25/11/2026.

Este documento reúne a arquitetura, as decisões e onde cada requisito do enunciado está no código. Os comandos de
execução e o dia a dia de desenvolvimento ficam no [README](../README.md). Cada cenário de falha tem um documento
próprio em [`docs/testes`](testes).

## Sumário

1. [Visão geral](#1-visão-geral)
2. [Arquitetura](#2-arquitetura)
3. [Serviços](#3-serviços)
4. [A saga do vídeo](#4-a-saga-do-vídeo)
5. [Mensageria](#5-mensageria)
6. [Dados: um banco por serviço](#6-dados-um-banco-por-serviço)
7. [Serviços de nuvem (MiniStack)](#7-serviços-de-nuvem-ministack)
8. [Provedores trocáveis (Strategy)](#8-provedores-trocáveis-strategy)
9. [Requisitos R1–R6](#9-requisitos-r1r6)
10. [Cenários de falha F1–F8](#10-cenários-de-falha-f1f8)
11. [Autoescala e teste de carga](#11-autoescala-e-teste-de-carga)
12. [Como rodar e endereços](#12-como-rodar-e-endereços)
13. [Roteiro de demonstração](#13-roteiro-de-demonstração)
14. [Limitações conhecidas](#14-limitações-conhecidas)

## 1. Visão geral

O StreamHub é uma plataforma de vídeos com **quarentena**:

1. O usuário faz login (usuário e senha, sem recuperação) e envia um vídeo, por arquivo ou link do YouTube.
2. O vídeo fica em **staging** até passar por duas checagens: **antivírus** (automático) e **revisão humana** (um
   avaliador aprova ou reprova com uma razão).
3. Aprovado, o vídeo é publicado em `/stream?id=<id>`, aberto a qualquer pessoa com o link, e os **seguidores** do
   autor recebem uma notificação.
4. Cada usuário tem uma **cota** de 10 vídeos (quarentena + publicados). Um vídeo reprovado devolve a vaga.

O tema cobre os três elementos exigidos no registro:

| Elemento do enunciado | No StreamHub |
|---|---|
| Transação distribuída com compensação | O upload atravessa `video`, `quota` e `scanner`. Uma rejeição apaga o arquivo da quarentena, devolve a cota e avisa o dono |
| Dependência lenta ou instável | O antivírus: latência sorteada (2 s ± 1,5 s), taxa de falha e taxa de "vírus" configuráveis |
| Evento com vários interessados | `VideoPublished` e `VideoRejected` são consumidos por `notification` **e** `quota` |

## 2. Arquitetura

O sistema roda inteiro na AWS emulada pelo [MiniStack](https://ministack.org), num único `docker compose up --build`.
Os serviços são tarefas ECS, trocam eventos por SNS/SQS, guardam os vídeos no S3 e usam uma instância RDS PostgreSQL
com um banco por serviço.

```mermaid
flowchart LR
    browser([Navegador])
    subgraph aws[MiniStack: AWS emulada]
        subgraph ecs[ECS: cluster streamhub]
            web["web<br/>PHP · login, páginas"]
            video["video<br/>Go · upload, saga, revisão"]
            scanner["scanner ×2–6<br/>Go · antivírus"]
            quota["quota<br/>C# · cota de vídeos"]
            notification["notification<br/>C# · seguir, notificações"]
            importer["importer<br/>Go · yt-dlp"]
        end
        sns{{"SNS<br/>1 tópico por evento"}}
        sqs{{"SQS<br/>1 fila por consumidor + DLQ"}}
        rds[("RDS PostgreSQL<br/>1 banco por serviço")]
        s3[("S3<br/>staging · videos")]
    end
    scaler["autoscaler<br/>escala o scanner pela fila"]
    browser --> web
    browser -- "vídeo (URL pré-assinada)" --> s3
    web -- HTTP --> video & quota & notification & importer
    importer -- "HTTP (upload)" --> video
    video & scanner & quota & notification & importer -- publica --> sns
    sns -- assinaturas --> sqs
    sqs -- consome --> video & scanner & quota & notification & importer
    video & scanner --> s3
    web & video & quota & notification & importer --> rds
    scaler -. "tamanho da fila → desiredCount" .-> scanner
```

Existe também um **modo local alternativo** (`docker-compose.local.yml`) com RabbitMQ e PostgreSQL em contêiner e
storage em volume. É o mesmo código: só mudam as variáveis de ambiente que escolhem as implementações (seção 8).

### Decisões de arquitetura

| Decisão | Por quê |
|---|---|
| **Microsserviços onde o limite é claro, monolito onde é mais prático** | Scanner, cota e notificação são independentes e escalam separados. A moderação mora dentro do `video`, porque só muda o estado do vídeo |
| **Saga orquestrada** pelo `video` | Um único serviço conhece a sequência, decide a compensação e guarda a linha do tempo (`video_history`). Mais fácil de explicar e depurar que uma coreografia |
| **Só o `video` muda o estado do vídeo** | Com réplicas e reentregas não há ordem garantida; centralizar as transições e conferir o estado atual em cada uma resolve a ordenação |
| **Outbox + inbox** em todo serviço com estado | Publicação e consumo atômicos com a mudança no banco, sem transação distribuída |
| **Antivírus antes da revisão humana** | O revisor nunca abre um arquivo infectado |
| **Importer como cliente do `video`** | O vídeo importado passa pela mesma quarentena, cota, antivírus e revisão, sem caminho paralelo |
| **Navegador baixa o vídeo direto do S3** | URL pré-assinada; os serviços não transportam bytes de vídeo na reprodução |
| **Player Video.js** | Player pronto, que só recebe a URL |

## 3. Serviços

Três linguagens (PHP, Go e C#), seis serviços, cada um com Dockerfile e `GET /health`.

| Serviço | Linguagem | Responsabilidade | Banco | Consome | Publica |
|---|---|---|---|---|---|
| `web` | PHP 8.3 + Yii2 | Login e sessão, páginas MVC, clientes HTTP dos serviços (injeção de dependências) | `accounts` | — | — |
| `video` | Go | Upload (**202**), saga, revisão humana, URLs de mídia | `video` | `QuotaReserved`, `QuotaRejected`, `VideoScanned` | `QuotaRequested`, `ScanRequested`, `VideoPublished`, `VideoRejected` |
| `scanner` | Go | Antivírus, sem estado, 2 a 6 réplicas na mesma fila | nenhum | `ScanRequested` | `VideoScanned` |
| `quota` | C# (.NET 10) | Cota por usuário, reserva atômica, devolução na compensação | `quota` | `QuotaRequested`, `VideoPublished`, `VideoRejected` | `QuotaReserved`, `QuotaRejected` |
| `notification` | C# (.NET 10) | Quem segue quem, notificações | `notification` | `VideoPublished`, `VideoRejected` | — |
| `importer` | Go | Importa do YouTube (yt-dlp + ffmpeg, melhor qualidade) e faz `POST /videos` em nome do usuário | `importer` | `ImportRequested` | `ImportRequested` |

### APIs HTTP

| Serviço | Rotas |
|---|---|
| `web` | `/` (login), `/register`, `/logout` (POST), `/home` (meus vídeos e upload), `/import`, `/review` (avaliador), `/videos` (admin: todos os vídeos), `/stream?id=<id>` e `/page/stream?id=<id>` (público), `/users` (seguir), `/notifications`, `/health` |
| `video` | `POST /videos` (multipart, aceita `Idempotency-Key`), `GET /videos`, `GET /videos/{id}`, `GET /videos/{id}/preview`, `POST /videos/{id}/review`, `GET /media/{bucket}/{key}` (storage local) |
| `quota` | `GET /quotas/{userId}` |
| `notification` | `POST /follows`, `DELETE /follows`, `GET /follows`, `GET /notifications`, `POST /notifications/read` |
| `importer` | `POST /imports` (**202**), `GET /imports`, `GET /imports/{id}` |

A autenticação é feita só pelo `web` (sessão PHP, senha com hash do Yii2). Os serviços internos recebem o usuário
nos headers `X-User-Id` e `X-User-Name` (ver limitações).

### Organização interna

- **Go:** dependências explícitas por construtor e interfaces pequenas junto de quem as usa. A configuração é lida no
  `main`; processos externos (yt-dlp) e HTTP ficam em adapters substituíveis. Detalhes em
  [services/BACKEND.md](../services/BACKEND.md).
- **C#:** minimal API; endpoints sem SQL, stores transacionais (`Postgres*Store`) e handlers de eventos separados,
  opções tipadas e validadas, um escopo de DI por mensagem consumida.
- **PHP:** Yii2 MVC, PSR-12, serviços e repositórios injetados pelo container, views só apresentam dados.
- **Bibliotecas compartilhadas:** `services/libs/go` (contratos, Bus, inbox/outbox, storage) e
  `services/libs/dotnet/StreamHub.Shared` (o equivalente em C#).

## 4. A saga do vídeo

```mermaid
stateDiagram-v2
    [*] --> PENDING_QUOTA: upload salvo em staging (202)
    PENDING_QUOTA --> SCANNING: QuotaReserved
    PENDING_QUOTA --> REJECTED_QUOTA: QuotaRejected
    SCANNING --> IN_REVIEW: VideoScanned CLEAN
    SCANNING --> REJECTED: INFECTED / ERROR / timeout
    IN_REVIEW --> PUBLISHED: revisor aprova
    IN_REVIEW --> REJECTED: revisor reprova (com razão)
    PUBLISHED --> [*]: VideoPublished → notifica seguidores
    REJECTED --> [*]: VideoRejected → devolve a cota, avisa o dono
```

```mermaid
sequenceDiagram
    actor U as Usuário
    participant W as web
    participant V as video
    participant Q as quota
    participant S as scanner
    participant N as notification
    actor R as Revisor
    U->>W: envia o vídeo
    W->>V: POST /videos
    V-->>W: 202 {id} (arquivo em staging, PENDING_QUOTA)
    V->>Q: QuotaRequested
    Q->>V: QuotaReserved
    V->>S: ScanRequested (prazo de 60 s)
    S->>V: VideoScanned CLEAN
    Note over V: IN_REVIEW
    R->>W: Aprovado
    W->>V: POST /videos/{id}/review
    Note over V: move staging → videos, PUBLISHED
    V->>N: VideoPublished (notifica o dono e os seguidores)
    V->>Q: VideoPublished (confirma a reserva)
```

| Passo | Função em [video/saga.go](../services/video/saga.go) |
|---|---|
| Início (upload) | `Start`: grava o vídeo e o `QuotaRequested` no outbox, na mesma transação |
| Cota reservada | `onQuotaReserved`: `SCANNING`, grava `scan_deadline` e enfileira `ScanRequested` |
| Cota recusada | `onQuotaRejected`: `REJECTED_QUOTA` |
| Resultado do scan | `onVideoScanned`: `IN_REVIEW`, ou rejeição por `VIRUS_FOUND` / `SCAN_ERROR` |
| Timeout | `ExpireScans`, a cada 2 s: rejeição por `SCAN_TIMEOUT` |
| Revisão | `Review`: `publish` ou `reject` com `REVIEW_REJECTED` |
| Compensação | `reject`: apaga o staging (prazo de 10 s, best-effort), enfileira `VideoRejected` |
| Guarda de estado | `lockVideo`: `SELECT ... FOR UPDATE` e conferência do estado esperado |

Cada transição grava uma linha em `video_history`, o que permite mostrar a linha do tempo de qualquer vídeo na
apresentação.

**Compensação de uma rejeição:**

| Passo desfeito | Quem desfaz | Como |
|---|---|---|
| Arquivo em staging | `video` | Exclusão no storage com prazo, best-effort |
| Vaga da cota | `quota` | Consome `VideoRejected`: apaga a linha de `reservations` e decrementa `used` (uma vez só) |
| Usuário sem saber | `notification` | Consome `VideoRejected`: notifica o dono com o motivo |

## 5. Mensageria

### Contratos e envelope

Os contratos ficam em [`contracts/`](../contracts/README.md), em JSON Schema. Toda mensagem usa o mesmo envelope:

```json
{
  "messageId": "6f1c...",
  "correlationId": "a2b9... (id do vídeo)",
  "type": "VideoPublished",
  "version": 1,
  "occurredAt": "2026-11-25T19:00:00Z",
  "payload": { "videoId": "a2b9...", "ownerId": 2, "ownerName": "ana", "title": "Meu vídeo" }
}
```

O `correlationId` é o id do vídeo e acompanha todos os eventos da saga, o que permite filtrar os logs de todos os
serviços por ele.

| Evento | Produtor | Consumidor(es) | Fila (MiniStack / local) |
|---|---|---|---|
| QuotaRequested | video | quota | `quota-events` / `quota.events` |
| QuotaReserved, QuotaRejected | quota | video | `video-events` / `video.events` |
| ScanRequested | video | scanner (N réplicas) | `scanner-scan-requested` / `scanner.scan-requested` |
| VideoScanned | scanner | video | `video-events` / `video.events` |
| VideoPublished, VideoRejected | video | notification **e** quota | `notification-events` e `quota-events` |
| ImportRequested | importer (API) | importer (workers) | `importer-import-requested` / `importer.import-requested` |

### Topologia

| | MiniStack (SNS/SQS) | Local (RabbitMQ) |
|---|---|---|
| Roteamento | Um tópico SNS `streamhub-<Tipo>` por evento | Exchange topic `events`, routing key = tipo |
| Fan-out | Cada fila SQS assina os tópicos que consome | Bindings `events` → fila |
| Filas | 5 filas SQS, cada uma com `<fila>-dlq` | 5 quorum queues, cada uma com `<fila>.dlq` via exchange `dlx` |
| Limite de tentativas | `maxReceiveCount: 4` | `x-delivery-limit: 3` |
| Nova tentativa | `ChangeMessageVisibility` de 3 s | `basic.reject(requeue)` |
| Mensagem em processamento | Visibilidade de 10 s, renovada durante o trabalho | Sem ack até o fim; prefetch 1 |
| Topologia criada por | [provision.py](../infra/ministack/provision.py) | [definitions.json](../infra/rabbitmq/definitions.json) |

### Outbox e inbox

```mermaid
flowchart LR
    subgraph tx1[transação do produtor]
        estado[UPDATE estado] --- outbox[(INSERT outbox)]
    end
    outbox -- "relay a cada 0,5 s<br/>(tenta de novo se o broker cair)" --> broker{{broker}}
    broker --> consumidor
    subgraph tx2[transação do consumidor]
        inbox[(INSERT processed_messages<br/>ON CONFLICT DO NOTHING)] --- efeito[efeito]
    end
    consumidor --> tx2
    tx2 -- "ack só depois do COMMIT" --> broker
```

- **Publicação:** sempre via outbox, na mesma transação da mudança de estado. Nenhuma regra de negócio chama
  `Publish` direto. A exceção é o `scanner`, que não tem banco: se a publicação falhar, a mensagem não é confirmada e
  volta para a fila.
- **Consumo:** o `messageId` vai para `processed_messages` na mesma transação do efeito. Se já existia, a mensagem é
  confirmada sem efeito.
- **Confirmação:** só depois do commit. Uma queda antes disso causa reentrega, e o inbox a torna inofensiva.

Código: Go em [postgres.go](../services/libs/go/postgres/postgres.go) (`Enqueue`, `RunOutboxRelay`,
`MarkProcessed`); C# em [Messaging.cs](../services/libs/dotnet/StreamHub.Shared/Messaging.cs) e
[OutboxRelay.cs](../services/libs/dotnet/StreamHub.Shared/OutboxRelay.cs).

### Por que SNS + SQS

O fan-out (`VideoPublished` → notification e quota) é exatamente o caso do SNS: um tópico, várias assinaturas. Cada
consumidor ganha a sua fila SQS, com DLQ, visibilidade e reentrega próprias, e pode ficar fora do ar sem perder
mensagens. A alternativa, EventBridge, acrescentaria regras de roteamento que o projeto não precisa. Usar só SQS
obrigaria o produtor a conhecer todos os consumidores.

## 6. Dados: um banco por serviço

Nenhum serviço lê ou escreve no banco de outro. No MiniStack, os bancos ficam numa instância RDS PostgreSQL, cada um
com usuário próprio (usuário e senha iguais ao nome do banco).

| Banco | Dono | Tabelas |
|---|---|---|
| `accounts` | web | `users` (senha com hash, `is_reviewer`) |
| `video` | video | `videos`, `video_history`, `outbox`, `processed_messages` |
| `quota` | quota | `quotas` (`used`, `quota_limit`), `reservations`, `outbox`, `processed_messages` |
| `notification` | notification | `follows`, `notifications`, `outbox`, `processed_messages` |
| `importer` | importer | `imports`, `outbox`, `processed_messages` |

Arquivos de vídeo não ficam no banco: ficam no S3, nos buckets `staging` (quarentena) e `videos` (aprovados).

## 7. Serviços de nuvem (MiniStack)

O enunciado pede pelo menos três categorias, com mensageria obrigatória. O StreamHub usa quatro, todas criadas por
script ([provision.py](../infra/ministack/provision.py)), nunca à mão:

| Categoria | Serviço | Por que ele, e não uma alternativa |
|---|---|---|
| Mensageria | **SNS + SQS** | Fan-out nativo, DLQ e visibilidade por fila (seção 5) |
| Banco de dados | **RDS PostgreSQL** | Inbox, outbox e guardas de estado exigem transações ACID e `SELECT ... FOR UPDATE`. O DynamoDB não tem transação com a mesma simplicidade |
| Armazenamento de objetos | **S3** | Quarentena separada dos aprovados; URL pré-assinada para o navegador baixar direto |
| Computação | **ECS** | Cada serviço é uma task definition; o scanner escala por `desiredCount`. Lambda não serviria para consumidores de longa duração nem para o ffmpeg do importer |

O `provision` roda a cada `docker compose up` e é idempotente. Ele cria os buckets, a instância RDS e seus bancos, os
tópicos, as filas com DLQ e as assinaturas, e o cluster ECS com os seis services. Por fim, imprime `MiniStack ready`.

Endpoints, credenciais e nomes de filas vêm de variáveis de ambiente (`AWS_ENDPOINT_URL`, `AWS_REGION`,
`SNS_TOPIC_PREFIX`, `DATABASE_URL`...). Para a AWS real, basta trocar o endpoint e as credenciais, sem mudar o código.

## 8. Provedores trocáveis (Strategy)

Todo recurso externo fica atrás de uma interface, e a implementação é escolhida por variável de ambiente. O código de
negócio não conhece o provedor.

| Recurso | Interface | Implementações | Variável | MiniStack | Local |
|---|---|---|---|---|---|
| Armazenamento | `Storage` ([storage.go](../services/libs/go/storage/storage.go)) | `local`, `s3` (AWS, MiniStack, R2, MinIO) | `STORAGE_DRIVER` | `s3` | `local` |
| Antivírus | `Engine` ([engine.go](../services/scanner/engine/engine.go)) | `random`, `eicar`, `clamav` | `SCANNER_DRIVER` | `eicar` | `random` |
| Mensageria | `Bus` ([bus.go](../services/libs/go/messaging/bus.go)), `IMessageBus` ([IMessageBus.cs](../services/libs/dotnet/StreamHub.Shared/IMessageBus.cs)) | `rabbitmq`, `sqs` | `BROKER_DRIVER` | `sqs` | `rabbitmq` |
| Banco | connection string | PostgreSQL local ou gerenciado | `DATABASE_URL` | RDS | contêiner |

O antivírus ainda é envolvido pelo decorator **`Unstable`** ([engines.go](../services/scanner/engine/engines.go)),
que simula a dependência instável (R5):

| Variável | Efeito | Padrão |
|---|---|---|
| `SCANNER_LATENCY_MS` | Tempo base de cada análise | 2000 |
| `SCANNER_LATENCY_JITTER_MS` | Variação sorteada em torno do tempo base | 1500 (análises de 0,5 a 3,5 s) |
| `SCANNER_FAIL_RATE` | Fração das análises que falham | 0 |
| `SCANNER_INFECTED_RATE` | Fração sorteada como infectada | 0 no MiniStack, 0,1 no local |

Para trocar em tempo de execução: `python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1`. No MiniStack, isso
gera uma nova revisão da task definition, sem reiniciar os demais serviços.

## 9. Requisitos R1–R6

| # | Requisito | Como o StreamHub atende | Onde |
|---|---|---|---|
| **R1** | At-least-once com idempotência | Inbox `processed_messages` gravado na mesma transação do efeito; publicação via outbox na mesma transação do estado; ack só depois do commit | [postgres.go](../services/libs/go/postgres/postgres.go), [Messaging.cs](../services/libs/dotnet/StreamHub.Shared/Messaging.cs) |
| **R2** | Controle de concorrência | Cota: `UPDATE quotas SET used = used + 1 WHERE used < quota_limit RETURNING used` (atômico). Saga: `SELECT ... FOR UPDATE` + estado esperado | `ReserveAsync` em [PostgresQuotaStore.cs](../services/quota/PostgresQuotaStore.cs), `lockVideo` em [saga.go](../services/video/saga.go) |
| **R3** | API assíncrona | `POST /videos` e `POST /imports` respondem **202** com o id; a página consulta o status a cada 3 s | [video/api.go](../services/video/api.go), [importer/api.go](../services/importer/api.go), [videos.js](../services/web/src/public/js/pages/videos.js) |
| **R4** | Consumidores concorrentes | Scanner com 2 a 6 tarefas ECS na mesma fila, uma mensagem por vez; só o `video` muda estado, com guarda | [provision.py](../infra/ministack/provision.py), [scaler.py](../infra/ministack/scaler.py), [scanner/worker.go](../services/scanner/worker.go) |
| **R5** | Dependência instável | Decorator `Unstable`: latência ± jitter, taxa de falha, taxa de infectados | [engines.go](../services/scanner/engine/engines.go) |
| **R6** | Reconexão | Consumidores SQS em laço de reconexão, com prazo por chamada; RabbitMQ: laço em Go e `AutomaticRecoveryEnabled` em C#. O outbox segura os eventos durante a queda | [sqs.go](../services/libs/go/messaging/sqs.go), [SqsBus.cs](../services/libs/dotnet/StreamHub.Shared/SqsBus.cs), [rabbitmq.go](../services/libs/go/messaging/rabbitmq.go), [RabbitMqBus.cs](../services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs) |

**Ordenação (R4):** com várias réplicas, não há ordem garantida entre mensagens. Por isso apenas o `video` muda o
estado do vídeo, e toda transição confere o estado atual. Um resultado duplicado, atrasado ou fora de ordem
encontra o vídeo em outro estado, é registrado no log e confirmado sem efeito.

**Garantia real:** o sistema não é "exatamente uma vez" no processamento: um scan pode ser repetido após uma queda.
Ele é "exatamente uma vez" no **efeito**, graças ao inbox e às guardas de estado.

## 10. Cenários de falha F1–F8

Cada cenário tem um roteiro Python em `scripts/demo` que provoca a falha de verdade, confere o resultado pela API,
pelos logs e por SQL (imprimindo `[OK]` ou `[FALHOU]`), desfaz a falha num `finally` e roda a **checagem de
sobrevivência** ([common.py](../scripts/demo/common.py)):

- todos os serviços respondem `/health` e o scanner tem as réplicas esperadas;
- as filas principais e os outboxes estão vazios;
- um upload novo completa a saga e a cota dele é devolvida.

O roteiro termina com código 1 se alguma verificação falhar. Sem flag usa o MiniStack; com `--local`, a stack
RabbitMQ.

| # | Cenário | Como provocamos | Resultado esperado | Tempo | Detalhes |
|---|---|---|---|---|---|
| F1 | Compensação | `SCANNER_FAIL_RATE=1` | `REJECTED`/`SCAN_ERROR`, staging apagado, cota devolvida, dono notificado | ~36 s | [F1](testes/F1-compensacao.md) |
| F2 | Serviço morre | `docker kill` na réplica que começou o scan | Mensagem reentregue a outra réplica, um único `IN_REVIEW` | ~25 s | [F2](testes/F2-servico-morre.md) |
| F3 | Duplicata | Mesmo `messageId` publicado 5 vezes | 1 linha no inbox, 1 notificação, 4 `duplicate ... ignored` | ~10 s | [F3](testes/F3-mensagem-duplicada.md) |
| F4 | Venenosa | Payload sem ids + corpo não JSON | 4 tentativas, DLQ; mensagem válida seguinte processada | ~21 s | [F4](testes/F4-mensagem-venenosa.md) |
| F5 | Corrida | 100 uploads simultâneos, cota 10 | 100 × 202, exatamente 10 reservas, 90 `REJECTED_QUOTA` | ~21 s | [F5](testes/F5-concorrencia.md) |
| F6 | Broker fora | MiniStack fora da rede por 30 s | Eventos no outbox, reconexão sem reinício, outbox drena | ~72 s | [F6](testes/F6-broker-fora.md) |
| F7 | Resposta tardia | Timeout de 3 s + `docker pause` no scanner | `SCAN_TIMEOUT` com compensação; resultado atrasado descartado | ~29 s | [F7](testes/F7-resposta-tardia.md) |
| F8 | Escala horizontal | Scanner com 3 réplicas, 9 uploads | Scans divididos entre as 3, nenhum efeito duplicado | ~28 s | [F8](testes/F8-escala.md) |

Os tempos foram medidos no MiniStack. A F6 passa de 30 s porque a própria queda exigida pelo enunciado dura 30 s.

Ferramentas de apoio:

- `python scripts/demo/monitor.py [--cpu]`: painel com filas, DLQs, réplicas e CPU. Deixe num segundo terminal.
- `python scripts/demo/set_env.py <serviço> VAR=valor`: troca variáveis à mão (falha surpresa).

**Falha surpresa (prever antes de executar):**

| Se derrubarem... | O que acontece |
|---|---|
| `quota` | Uploads seguem respondendo 202 e ficam em `PENDING_QUOTA`; os `QuotaRequested` esperam na fila. Quando o ECS repõe a tarefa, as reservas são feitas e a saga continua |
| `notification` | Nada trava; as notificações ficam na fila e aparecem quando ele volta |
| todas as réplicas do `scanner` | Vídeos esperam em `SCANNING`; depois de 60 s expiram (`SCAN_TIMEOUT`) e são compensados. Os resultados que chegarem depois são descartados (como na F7) |
| `video` | Upload e revisão ficam indisponíveis (é a API de entrada). Os eventos dos outros serviços esperam na fila `video-events`; ao voltar, a saga continua e `ExpireScans` trata os prazos vencidos |
| `web` | Só a interface cai; as APIs e a saga seguem funcionando |
| o MiniStack inteiro | Cai a "região": `docker compose up -d` recria as tarefas, o RDS volta do volume e os outboxes drenam |

## 11. Autoescala e teste de carga

O controlador [scaler.py](../infra/ministack/scaler.py) roda no contêiner `autoscaler` e, a cada 10 s, calcula
`ceil((prontas + em processamento) / 5)` limitado entre 2 e 6 tarefas para a fila `scanner-scan-requested`. Ele
sobe na hora e só reduz para 2 depois de 60 s seguidos de fila vazia, para não oscilar.

`python scripts/demo/load_test.py --rate 3 --duration 60` envia uploads num ritmo fixo e mostra a cada 3 s envios,
latência HTTP p95, fila, DLQ, réplicas e status das sagas. A latência HTTP continua baixa enquanto a fila cresce e
as réplicas sobem. Detalhes em [teste de carga](testes/teste-de-carga.md).

### Bônus do enunciado

| Bônus | Situação |
|---|---|
| Autoescala de um consumidor pelo tamanho da fila | **Implementado**: scanner de 2 a 6 tarefas ECS |
| Infraestrutura como código | Parcial: toda a infraestrutura é criada por script versionado (`provision.py`, boto3), mas não por Terraform, Bicep, Pulumi ou CDK |
| Tracing com OpenTelemetry | Não implementado; o `correlationId` permite seguir uma saga pelos logs |
| CQRS | Não implementado |
| Versionamento de eventos | Não implementado; o envelope já carrega `version` |

## 12. Como rodar e endereços

```powershell
docker compose up --build                            # MiniStack (modo da defesa)
docker compose -f docker-compose.local.yml up --build # modo local (RabbitMQ)
pip install -r scripts/demo/requirements.txt          # boto3, para os roteiros no MiniStack
pwsh scripts/stop-ministack.ps1                       # encerra o MiniStack (tarefas ECS e RDS inclusos)
```

| Recurso | MiniStack | Local |
|---|---|---|
| Aplicação (admin / admin é avaliador) | http://localhost:18080 | http://localhost:8080 |
| video / quota / notification / importer | :18081 / :18082 / :18083 / :18084 | :8081 / :8082 / :8083 / :8084 |
| Broker | SNS/SQS em http://localhost:4566 | RabbitMQ UI http://localhost:15672 (streamhub / streamhub) |
| PostgreSQL | contêiner `ministack-rds-*` | `:5432` (postgres / postgres) |

Consultas rápidas no banco:

```powershell
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select status, count(*) from videos group by 1"
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select status, note, created_at from video_history where video_id='<id>' order by id"
```

## 13. Roteiro de demonstração

1. **Fluxo feliz (2 min):** crie os usuários A e B; B segue A em *Usuários*. A envia um vídeo em *Meus vídeos* (a
   resposta é imediata e o status muda sozinho). Como `admin`, abra *Revisão* e aprove. B recebe a notificação com o
   link `/stream?id=<id>`, que abre sem login.
2. **Arquitetura (3 min):** o diagrama da seção 2, a saga da seção 4 e a tabela de serviços de nuvem da seção 7.
3. **Falha escolhida pelo professor:** abra `monitor.py` num terminal e rode o roteiro correspondente no outro.
   Explique com o documento da falha em `docs/testes` e mostre a linha do tempo no banco.
4. **Carga e autoescala (opcional, 3 min):** `load_test.py` com `monitor.py --cpu` lado a lado.

## 14. Limitações conhecidas

- **Autenticação interna:** os serviços confiam nos headers `X-User-Id`/`X-User-Name` enviados pelo `web`. Numa
  implantação real, seria necessário um token assinado (JWT) ou mTLS entre os serviços.
- **Efeito externo fora da transação:** mover ou apagar arquivos no S3 não participa da transação SQL. A exclusão na
  compensação tem prazo e é best-effort; em falhas raras pode sobrar um arquivo órfão no staging.
- **Sessão do `web` em arquivo:** mais de uma réplica do `web` exigiria sessão compartilhada.
- **APIs com uma réplica e porta fixa no MiniStack:** só o scanner escala. Uma implantação real usaria balanceador e
  descoberta de serviços.
- **Importer:** vídeos na qualidade máxima podem vir em AV1/VP9, que podem não tocar no Safari. Se o YouTube mudar e
  o download quebrar, um rebuild da imagem baixa o yt-dlp mais recente.
- **Troca de storage não migra arquivos** entre `local` e `s3`.
- **Controlador de escala próprio:** não é o Application Auto Scaling da AWS, que tem limitações no MiniStack.

## Referências

- [README](../README.md): como rodar, estrutura e comandos.
- [COMPONENTES.md](COMPONENTES.md): cada componente, com quem se conecta e por qual biblioteca.
- [contracts/README.md](../contracts/README.md): eventos, produtores e consumidores.
- [services/BACKEND.md](../services/BACKEND.md): composição dos backends, testes Go e C#.
- [infra/ministack/README.md](../infra/ministack/README.md): detalhes do MiniStack e tempos do SNS/SQS.
- [services/web/README.md](../services/web/README.md): estrutura do frontend Yii2.
