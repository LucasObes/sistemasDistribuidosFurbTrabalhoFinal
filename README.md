# StreamHub: plataforma de vídeos com quarentena

Trabalho final de Sistemas Distribuídos (FURB). Um usuário envia um vídeo. O vídeo fica em
**quarentena (staging)** até passar pela **análise de vírus** e pela **revisão humana**. Só então é
publicado em `/stream?id=<id>` e os **seguidores** do autor são notificados.

## Como rodar

```powershell
docker compose up --build
```

| O quê | Onde |
|---|---|
| Aplicação | http://localhost:8080 (avaliador: **admin / admin**) |
| RabbitMQ (filas, DLQs) | http://localhost:15672 (streamhub / streamhub) |
| Vídeo público | `http://localhost:8080/stream?id=<id>` (também `/page/stream?id=<id>`) |

Roteiro rápido: crie dois usuários, A e B. Em *Usuários*, B segue A. A envia um vídeo em *Meus vídeos*.
Entre como `admin` em *Revisão* e aprove o vídeo. B recebe uma notificação com o link.

## Arquitetura

```mermaid
flowchart LR
    browser([Navegador])
    subgraph app[docker compose]
        web["web<br/>PHP · login, páginas"]
        video["video<br/>Go · upload, saga, revisão"]
        scanner["scanner ×2<br/>Go · antivírus"]
        quota["quota<br/>C# · cota de vídeos"]
        notification["notification<br/>C# · seguir, notificações"]
        importer["importer<br/>Go · yt-dlp"]
        mq{{RabbitMQ}}
        pg[("Postgres<br/>1 banco por serviço")]
        storage[("Storage<br/>local ou S3")]
    end
    browser --> web
    browser -- "vídeo (URL assinada)" --> storage
    web -- HTTP --> video & quota & notification & importer
    importer -- "HTTP (upload)" --> video
    video <--> mq
    scanner <--> mq
    quota <--> mq
    notification <--> mq
    importer <--> mq
    video --> storage
    scanner -- lê --> storage
    web & video & quota & notification & importer --> pg
```

| Serviço | Linguagem | Responsabilidade | Banco |
|---|---|---|---|
| `web` | PHP 8.3 + Yii2 | Login (usuário/senha, sem recuperação), páginas MVC, clientes HTTP com injeção de dependências | `accounts` |
| `video` | Go | Recebe o upload (**202**), orquestra a saga, revisão humana, serve a mídia local | `video` |
| `scanner` | Go | Análise de vírus (2 réplicas competindo na mesma fila) | nenhum (sem estado) |
| `quota` | C# | Cota de vídeos por usuário (padrão 10), com reserva atômica | `quota` |
| `notification` | C# | Quem segue quem e notificações | `notification` |
| `importer` | Go | Importa do YouTube pelo link: baixa na melhor qualidade (yt-dlp + ffmpeg) e envia ao `video` como um upload comum | `importer` |

Por que a divisão ficou assim: a moderação está dentro do `video` (monolito onde é mais prático), porque ela só
muda o estado do vídeo. Scanner, cota e notificação são independentes, escalam separadamente e
se comunicam apenas por eventos.

O `importer` é um "cliente" do `video`: baixa o vídeo do YouTube e faz `POST /videos` em nome do usuário, então o
vídeo importado passa pela mesma quarentena, cota, antivírus e revisão. O pedido responde **202** na hora e o
download roda num worker (fila `importer.import-requested`). O header `Idempotency-Key: <importId>` garante que
uma reentrega da mensagem não cria um vídeo duplicado. Acesse em *Meus vídeos → Importar do YouTube* (`/import`).

### A saga do vídeo (orquestrada pelo `video`)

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

* A análise de vírus vem antes da revisão, então o revisor nunca vê um arquivo infectado.
* Na **compensação** de uma rejeição, o arquivo é apagado do staging, a cota é devolvida (o `quota` consome
  `VideoRejected`) e o dono é notificado.
* Os contratos das mensagens ficam em [`contracts/`](contracts/README.md) (JSON Schema e envelope comum).

## Provedores trocáveis (padrão Strategy)

Cada recurso externo fica atrás de uma interface. A implementação é escolhida por variável de ambiente:

| Recurso | Interface | Implementações | Variável |
|---|---|---|---|
| Armazenamento | `Storage` ([storage.go](services/libs/go/storage/storage.go)) | `local` (padrão, volume Docker), `s3` (AWS, MiniStack, Cloudflare R2, MinIO…) | `STORAGE_DRIVER` |
| Antivírus | `Engine` ([engine.go](services/scanner/engine/engine.go)) | `random` (padrão), `eicar`, `clamav` | `SCANNER_DRIVER` |
| Mensageria | `Bus` ([bus.go](services/libs/go/messaging/bus.go)), `IMessageBus` ([IMessageBus.cs](services/libs/dotnet/StreamHub.Shared/IMessageBus.cs)) | `rabbitmq` | `BROKER_DRIVER` |
| Banco | connection string | Postgres local ou gerenciado (RDS etc.) | `DATABASE_URL` |

Para usar S3 (emulado pelo [MiniStack](https://hub.docker.com/r/ministackorg/ministack)), rode o comando abaixo. Os
buckets são criados por [script](infra/ministack/create-buckets.sh):

```powershell
docker compose -f docker-compose.yml -f docker-compose.aws.yml up --build
```

Para adicionar um provedor novo, implemente a interface e inclua um `case` na factory (`FromEnv`).

## Requisitos de sistemas distribuídos (onde estão no código)

| # | Como foi feito | Código |
|---|---|---|
| **R1** At-least-once + idempotência | Cada consumidor grava o `messageId` em `processed_messages` **na mesma transação** do efeito. Os eventos são publicados via **outbox**, gravado na mesma transação da mudança de estado. | Go: `MarkProcessed`/`Enqueue` em [libs/go/postgres](services/libs/go/postgres/postgres.go) (usado por `video` e `importer`). C#: [Messaging.cs](services/libs/dotnet/StreamHub.Shared/Messaging.cs) |
| **R2** Concorrência | O recurso escasso é a cota. `UPDATE quotas SET used = used + 1 WHERE used < quota_limit` é atômico. Na saga, `SELECT … FOR UPDATE` checa o estado esperado. | `ReserveAsync` em [PostgresQuotaStore.cs](services/quota/PostgresQuotaStore.cs), `lockVideo` em [video/saga.go](services/video/saga.go) |
| **R3** API assíncrona | `POST /videos` responde **202** com o `id`. A página consulta o status a cada 3s. | `upload` em [video/api.go](services/video/api.go), [VideoController](services/web/src/controllers/VideoController.php), [videos.js](services/web/src/public/js/pages/videos.js) |
| **R4** Consumidores concorrentes | O `scanner` roda com 2 réplicas na fila `scanner.scan-requested` (prefetch 1). | [docker-compose.yml](docker-compose.yml) |
| **R5** Dependência instável | O decorator `Unstable` envolve o antivírus: `SCANNER_LATENCY_MS`, `SCANNER_FAIL_RATE`, `SCANNER_INFECTED_RATE`. | [scanner/engine/engines.go](services/scanner/engine/engines.go) |
| **R6** Reconexão | Go: loop de reconexão no consumidor. C#: `AutomaticRecoveryEnabled`. Enquanto o broker está fora, o outbox guarda os eventos. | [rabbitmq.go](services/libs/go/messaging/rabbitmq.go), [RabbitMqBus.cs](services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs) |

**Ordenação (R4):** com réplicas, não há garantia de ordem entre mensagens. Por isso, apenas o `video`
muda o estado do vídeo, e toda transição confere o estado atual. Mensagens fora de ordem ou atrasadas
(por exemplo, um resultado de scan que chega depois do timeout) são descartadas e registradas no log.

**Mensagens venenosas:** as filas são *quorum queues* com `x-delivery-limit: 3`. Em caso de falha, o consumidor faz
`basic.reject(requeue)` (desde o RabbitMQ 4.3, `nack` não conta para o limite). Após 4 tentativas, a mensagem
vai para `<fila>.dlq`. A topologia está em [definitions.json](infra/rabbitmq/definitions.json).

## Cenários de falha (demonstração)

Os scripts usam PowerShell 7 (`pwsh`).

| # | Como provocar | O que observar |
|---|---|---|
| **F1** Compensação | `$env:SCANNER_FAIL_RATE=1; docker compose up -d scanner` e envie um vídeo | O vídeo vai para `REJECTED` (`SCAN_ERROR`), o arquivo sai do staging, a cota é devolvida (`GET localhost:8082/quotas/<userId>`) e o dono é notificado |
| **F2** Serviço morre | `$env:SCANNER_LATENCY_MS=10000; docker compose up -d scanner`, envie um vídeo e rode `docker kill` na réplica que logou `scanning` | A mensagem sem ack é reentregue à outra réplica, e o vídeo avança uma única vez |
| **F3** Duplicata | `pwsh scripts/f3-duplicates.ps1` | 5 envios do mesmo `messageId` geram 1 notificação, com o log `duplicate … ignored` |
| **F4** Venenosa | `pwsh scripts/f4-poison.ps1` | Os logs mostram `attempt=1..4` e depois a mensagem vai para `*.dlq`. As outras mensagens continuam sendo processadas |
| **F5** Corrida | `pwsh scripts/f5-concurrency.ps1` | 100 uploads simultâneos do mesmo usuário (cota 10) resultam em **exatamente 10** reservas e 90 `REJECTED_QUOTA` |
| **F6** Broker fora | `docker compose stop rabbitmq`, envie um vídeo (responde 202), espere 30s e rode `docker compose start rabbitmq` | Os eventos aguardam no `outbox` e são enviados quando o broker volta. Os serviços reconectam sozinhos (logs `recovered`/`consuming`) |
| **F7** Resposta tardia | `$env:SCANNER_LATENCY_MS=15000; $env:SCAN_TIMEOUT_SECONDS=6; docker compose up -d scanner video` | O vídeo vai para `REJECTED` (`SCAN_TIMEOUT`) com compensação. O resultado atrasado é descartado (`late or duplicate scan result discarded`) |
| **F8** Escala | `docker compose up -d --scale scanner=3` e rode o F5 | `docker compose logs scanner \| Select-String "scan finished"` mostra a carga dividida entre as réplicas |

Para voltar ao normal, feche o terminal (ou rode `Remove-Item env:NOME`) e execute `docker compose up -d`.
Para um demo previsível, use `$env:SCANNER_INFECTED_RATE=0` (o padrão marca 10% dos vídeos como infectados).

Para ver o estado nos bancos: `docker compose exec postgres psql -U postgres -d video -c "select status, count(*) from videos group by 1"`
(bancos disponíveis: `accounts`, `video`, `quota`, `notification`, `importer`).

## Nuvem

Por padrão, tudo roda local: storage em volume, Postgres e RabbitMQ em contêiner. A mensageria é o RabbitMQ em
contêiner, então, para cumprir as 3 categorias de nuvem exigidas, as outras duas precisam ser serviços gerenciados:

* **Armazenamento de objetos:** S3 via MiniStack (`docker-compose.aws.yml`), já implementado.
* **Banco de dados:** RDS (no MiniStack ou na AWS). Basta apontar `DATABASE_URL` para ele, sem mudar o código.

## Estrutura

```
contracts/            JSON Schemas do envelope e dos eventos
infra/                Postgres (bancos por serviço), RabbitMQ (filas/DLQs), MiniStack (buckets)
scripts/              Demos F3, F4, F5
services/
  libs/go             mensageria, storage e contratos compartilhados (Go)
  libs/dotnet         mensageria, inbox/outbox e contratos compartilhados (C#)
  web/                PHP + Yii2 (MVC, DI, jQuery, assets por página)
  video/  scanner/  importer/    Go
  quota/  notification/  C#
```

## Desenvolvimento do frontend

A estrutura e os comandos do serviço Yii2 estão em [services/web/README.md](services/web/README.md).
O visual continua em Pico CSS e Video.js. jQuery é instalado pelo Composer e publicado pelo Yii2;
os arquivos próprios de JS e CSS ficam em `src/public/js` e `src/public/css`.
O build Docker instala as dependências a partir de `composer.lock`.

## Desenvolvimento dos backends

A composição de dependências, os adapters e os comandos de teste Go/C# estão em
[services/BACKEND.md](services/BACKEND.md). Os testes podem ser executados integralmente em Docker,
sem instalar Go ou .NET na máquina. O script `scripts/test-backends.ps1` valida integrações e concorrência
com asserções e espera pelos estados finais.
# Ambiente AWS local completo

O modo MiniStack com S3, RDS PostgreSQL, SNS/SQS, ECS e escala local do scanner está documentado
em [infra/ministack/README.md](infra/ministack/README.md). Inicie com
`pwsh scripts/start-ministack.ps1` e acesse http://localhost:18080.
A stack padrão e o override S3 anterior continuam disponíveis.

## Painel de carga e autoescala

Execute `pwsh scripts/start-ministack.ps1 -LoadTest` e acesse http://localhost:18085 para
acompanhar carga crescente, fila SQS, réplicas ECS, CPU e memória por serviço. O perfil de
demonstração usa 2 s de latência no scanner e redução de escala após 30 s de fila vazia.
Procedimento, limites, métricas e limpeza estão em [services/loadtest/README.md](services/loadtest/README.md).

## Checklist técnico em PDF

O inventário de URLs/URIs e portas, a implementação atual e as pendências dos requisitos do trabalho
estão em [output/pdf/Checklist_StreamHub_URLs_e_Requisitos.pdf](output/pdf/Checklist_StreamHub_URLs_e_Requisitos.pdf).
O documento é um retrato da revisão de 22/11/2026 e distingue implementação, testes executados e
cenários ainda pendentes. O conteúdo e a geração ficam em `scripts/build-project-checklist.py`
(requer ReportLab e fontes Arial do Windows); atualize as evidências antes de gerar uma nova versão.

O espaçamento do código próprio pode ser conferido com `python scripts/check-spacing.py`.
Use `python scripts/check-spacing.py --fix` para aplicar a convenção de linhas em branco, seguido
dos verificadores de cada linguagem.
