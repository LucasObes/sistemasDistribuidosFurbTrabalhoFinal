# StreamHub: componentes e como eles se conectam

Este documento lista as peças do sistema. Para cada uma, diz o que ela é, o que faz e com quem fala (protocolo e
biblioteca). A arquitetura e as decisões de projeto ficam na [documentação técnica](DOCUMENTACAO-TECNICA.md).

Os endereços abaixo são do modo MiniStack (padrão). As diferenças do modo local (RabbitMQ) estão na
[última seção](#modo-local-o-que-muda).

## Mapa das conexões

```mermaid
flowchart LR
    subgraph navegador[Navegador]
        pages["Páginas HTML<br/>Pico CSS + jQuery"]
        player["Player<br/>Video.js 8"]
    end
    web["web<br/>PHP 8.3 · Yii2 · Apache"]
    video["video<br/>Go"]
    scanner["scanner<br/>Go"]
    importer["importer<br/>Go + yt-dlp + ffmpeg"]
    quota["quota<br/>C# · ASP.NET"]
    notification["notification<br/>C# · ASP.NET"]
    sns{{"SNS"}}
    sqs{{"SQS"}}
    s3[("S3")]
    rds[("RDS PostgreSQL")]
    scaler["autoscaler<br/>Python + boto3"]
    youtube(("YouTube"))

    pages -- "HTTP: formulários + AJAX (polling)" --> web
    player -- "HTTP GET com Range<br/>(URL pré-assinada)" --> s3
    web -- "HTTP/JSON via cURL" --> video & quota & notification & importer
    web -- "PDO pgsql" --> rds
    importer -- "yt-dlp (processo)" --> youtube
    importer -- "HTTP multipart<br/>POST /videos" --> video
    video & scanner -- "aws-sdk-go-v2 (S3)" --> s3
    video & scanner & importer -- "aws-sdk-go-v2 (SNS)" --> sns
    quota & notification -- "AWSSDK.SimpleNotificationService" --> sns
    sns -- "assinatura" --> sqs
    sqs -- "aws-sdk-go-v2 (SQS)" --> video & scanner & importer
    sqs -- "AWSSDK.SQS" --> quota & notification
    video & importer -- "pgx/v5" --> rds
    quota & notification -- "Npgsql + Dapper" --> rds
    scaler -- "boto3 (SQS + ECS)" --> sqs
```

## Interface (navegador)

### Páginas

- **O que é:** HTML gerado no servidor pelas views do Yii2, estilizado com o **Pico CSS** (carregado por CDN). O
  comportamento das páginas usa o **jQuery** que vem com o Yii2 (`yii\web\YiiAsset`).
- **Como se conecta:** formulários comuns (POST com token CSRF) e chamadas AJAX para o próprio `web`. Nunca fala
  direto com os outros serviços.
- **Atualização automática:** o componente [`polling.js`](../services/web/src/public/js/components/polling.js)
  consulta o `web` em intervalos e só agenda a próxima consulta quando a anterior termina. Ele pausa quando a aba está
  escondida e para em 401/403.
  - *Meus vídeos* ([`videos.js`](../services/web/src/public/js/pages/videos.js)): a cada 3 s, chama
    `/api?action=my-videos`, que devolve a tabela já renderizada (HTML parcial) e o uso da cota.
  - *Importar* ([`imports.js`](../services/web/src/public/js/pages/imports.js)): a cada 2 s, chama `/api?action=my-imports`.
  - O envio do vídeo também é AJAX: o formulário é enviado por `$.ajax` e a tabela é atualizada sem recarregar a
    página.
- **Assets:** cada página registra seus JS e CSS por um `AssetBundle` em
  [`services/web/src/assets`](../services/web/src/assets); as views não têm scripts inline.

### Player de vídeo

- **O que é:** o **Video.js 8.10**, carregado por CDN (`vjs.zencdn.net`) pelo
  [`PlayerAsset`](../services/web/src/assets/PlayerAsset.php). Não há player próprio.
- **Como é montado:** a view [`_player.php`](../services/web/src/views/video/_player.php) gera uma tag `<video>`
  comum, com `data-player` e um `<source>` que já traz a URL do arquivo. O
  [`player.js`](../services/web/src/public/js/components/player.js) chama `videojs(elemento, {fluid: true})` em cada
  `[data-player]`.
- **De onde vem a URL:** a página `/stream?id=<id>` pede o vídeo ao `video` (`GET /videos/{id}`). Para vídeo
  publicado, a resposta traz `playbackUrl`: uma URL **pré-assinada** do S3, válida por 2 h, gerada pelo
  `PresignClient` do aws-sdk-go-v2. A tela de revisão usa `GET /videos/{id}/preview`, que assina o arquivo da
  quarentena por 30 min.
- **Como se conecta:** o navegador baixa o vídeo **direto do S3** (`http://localhost:4566/videos/...`) por HTTP, com
  requisições `Range` para avançar e voltar. Os serviços não transportam os bytes do vídeo durante a reprodução.
- **Modo local:** a URL aponta para o próprio `video` (`/media/{bucket}/{key}?exp=...&sig=...`). A assinatura é um
  HMAC-SHA256, e o arquivo é servido com `http.ServeFile`, que também aceita `Range`.

## Serviços

### web (PHP)

- **O que é:** PHP 8.3 com **Yii2** (MVC) rodando no **Apache** (imagem `php:8.3-apache`). É a única porta de entrada
  do usuário.
- **O que faz:** login e cadastro, sessão, páginas, e repassa as ações do usuário para os serviços.
- **Autenticação:** senha com hash do Yii2 (`Security::generatePasswordHash`, bcrypt) na tabela `users` do banco
  `accounts`. A sessão PHP fica em arquivo, num cookie `streamhub-session`. O comando
  [`SetupController`](../services/web/src/commands/SetupController.php) cria a tabela e o usuário `admin`/`admin`
  (avaliador).
- **Como se conecta:**
  - ao banco `accounts` (RDS) via **PDO pgsql** (`yii\db\Connection`);
  - aos serviços via HTTP/JSON com **cURL** ([`CurlHttpClient`](../services/web/src/http/CurlHttpClient.php)), por
    trás de um [`ServiceGateway`](../services/web/src/http/ServiceGateway.php) que conhece o endereço de cada
    serviço. Os endereços vêm do ambiente e são registrados no container de DI em
    [`config/common.php`](../services/web/src/config/common.php);
  - a identidade do usuário vai nos headers `X-User-Id` e `X-User-Name` (montados em `User::headers()`);
  - o upload é repassado ao `video` como multipart (`CURLFile`), com prazo de 300 s; as demais chamadas têm 5 s.
- **Organização:** controllers finos, regras em `services/` (`VideoService`, `QuotaService`, `NotificationService`,
  `ImportService`, `AccountService`), acesso ao banco em `repositories/`. Detalhes em
  [services/web/README.md](../services/web/README.md).

### video (Go)

- **O que é:** serviço Go com o roteador `net/http` da biblioteca padrão. É o **orquestrador da saga** e o dono do
  estado dos vídeos.
- **O que faz:**
  - recebe o upload (`POST /videos`), grava o arquivo na quarentena e responde **202**;
  - conduz a saga (cota → antivírus → revisão → publicação ou rejeição);
  - expira scans atrasados (verificação a cada 2 s);
  - registra a revisão humana;
  - gera URLs pré-assinadas para o player.
- **Como se conecta:**
  - **S3** via **aws-sdk-go-v2** (`service/s3`): `PutObject` no bucket `staging`, `CopyObject` + `DeleteObject` para
    mover para `videos` na aprovação, `DeleteObject` na compensação, presign para o player;
  - **SNS** via aws-sdk-go-v2 (`service/sns`): o relay do outbox publica `QuotaRequested`, `ScanRequested`,
    `VideoPublished` e `VideoRejected` nos tópicos `streamhub-<Tipo>`;
  - **SQS** via aws-sdk-go-v2 (`service/sqs`): consome a fila `video-events` (resultados da cota e do scanner);
  - **RDS** via **pgx/v5** (`pgxpool`): banco `video`, com as tabelas `videos`, `video_history`, `outbox` e
    `processed_messages`.
- **Código:** [main.go](../services/video/main.go) (composição), [api.go](../services/video/api.go) (HTTP),
  [saga.go](../services/video/saga.go) (regras), [repository.go](../services/video/repository.go) (consultas).

### scanner (Go)

- **O que é:** worker Go **sem estado e sem banco**. Roda de 2 a 6 réplicas consumindo a mesma fila. Tem só um
  servidor HTTP de `/health`.
- **O que faz:** recebe um `ScanRequested`, **abre o arquivo da quarentena no S3** (`GetObject`, em streaming),
  passa o conteúdo pelo motor antivírus e publica um `VideoScanned` com `CLEAN`, `INFECTED` ou `ERROR`. O resultado
  inclui o id da réplica (o hostname do contêiner).
- **Motores** (Strategy, escolhido por `SCANNER_DRIVER` em [engine.go](../services/scanner/engine/engine.go)):

  | Motor | Como analisa |
  |---|---|
  | `random` | Lê o arquivo inteiro e sorteia "infectado" com a probabilidade `SCANNER_INFECTED_RATE` |
  | `eicar` (padrão no MiniStack) | Procura no arquivo a assinatura de teste **EICAR**, padrão da indústria antivírus |
  | `clamav` | Envia o arquivo a um **clamd** real por TCP (`CLAMAV_ADDR`) usando o protocolo `INSTREAM`, em blocos de 64 KB |

- **Dependência instável (R5):** todo motor é envolvido pelo decorator `Unstable`
  ([engines.go](../services/scanner/engine/engines.go)). Ele espera um tempo sorteado
  (`SCANNER_LATENCY_MS` ± `SCANNER_LATENCY_JITTER_MS`, padrão 2 s ± 1,5 s) e falha com a probabilidade
  `SCANNER_FAIL_RATE`.
- **Como se conecta:**
  - **SQS** via aws-sdk-go-v2: consome `scanner-scan-requested`, uma mensagem por vez;
  - **S3** via aws-sdk-go-v2: lê o arquivo do bucket `staging`;
  - **SNS** via aws-sdk-go-v2: publica `VideoScanned` **direto**, sem outbox, porque não tem banco. Se a publicação
    falhar, a mensagem não é confirmada e volta para a fila.
- **Código:** [main.go](../services/scanner/main.go), [worker.go](../services/scanner/worker.go).

### importer (Go)

- **O que é:** serviço Go que importa vídeos de um link do YouTube. A imagem (Debian) traz o **yt-dlp** (binário
  oficial mais recente), o **ffmpeg** e o **Deno**, runtime JavaScript que o yt-dlp exige para extrair todos os
  formatos do YouTube.
- **O que faz:**
  1. `POST /imports` grava a importação como `QUEUED` e enfileira um `ImportRequested` (outbox), respondendo 202;
  2. um worker consome a mensagem e executa o **yt-dlp** como processo filho (`os/exec`), com o formato
     `bv*+ba/b`: melhor vídeo + melhor áudio, sem limite de resolução;
  3. o **ffmpeg** (chamado pelo yt-dlp) junta vídeo e áudio num `.mp4`. O progresso é lido da saída do yt-dlp e
     gravado no banco (`DOWNLOADING` com porcentagem);
  4. o arquivo é enviado ao `video` como se fosse o próprio usuário (`UPLOADING` → `DONE`).
- **Como se conecta:**
  - **YouTube**, indiretamente, pelo processo `yt-dlp`;
  - **video** via HTTP multipart (`net/http` + `mime/multipart`), em streaming (o arquivo pode ter GBs). Ele envia
    `X-User-Id`/`X-User-Name` do dono e `Idempotency-Key` = id da importação: se o worker repetir o envio, o `video`
    devolve o mesmo vídeo em vez de criar outro;
  - **SNS/SQS** via aws-sdk-go-v2: publica e consome a própria fila `importer-import-requested` (2 workers, cada um
    com um download por vez);
  - **RDS** via pgx/v5: banco `importer`.
- **Por que passa pelo `video`:** o vídeo importado segue o mesmo caminho do upload manual (quarentena, cota,
  antivírus e revisão), sem atalho.
- **Código:** [downloader.go](../services/importer/downloader.go), [uploader.go](../services/importer/uploader.go),
  [worker.go](../services/importer/worker.go).

### quota (C#)

- **O que é:** **ASP.NET Core minimal API** no .NET 10 (imagem `aspnet:10.0`).
- **O que faz:** controla quantos vídeos cada usuário pode ter (padrão 10). Reserva uma vaga ao receber
  `QuotaRequested`, confirma em `VideoPublished` e devolve em `VideoRejected`. A reserva é atômica no próprio SQL:
  `UPDATE quotas SET used = used + 1 WHERE used < quota_limit RETURNING used`.
- **Como se conecta:**
  - **SQS** via **AWSSDK.SQS**: consome `quota-events`, num `BackgroundService` (`QueueConsumer`) que abre um escopo
    de DI por mensagem;
  - **SNS** via **AWSSDK.SimpleNotificationService**: o `OutboxRelay` publica `QuotaReserved` e `QuotaRejected`;
  - **RDS** via **Npgsql** + **Dapper**: banco `quota`, com as tabelas `quotas`, `reservations`, `outbox` e
    `processed_messages`;
  - **HTTP:** `GET /quotas/{userId}`, que o `web` usa para mostrar "x / 10".
- **Código:** [Program.cs](../services/quota/Program.cs),
  [PostgresQuotaStore.cs](../services/quota/PostgresQuotaStore.cs),
  [QuotaMessageHandler.cs](../services/quota/QuotaMessageHandler.cs).

### notification (C#)

- **O que é:** ASP.NET Core minimal API no .NET 10, igual ao `quota` na estrutura.
- **O que faz:** guarda quem segue quem e as notificações. Em `VideoPublished`, notifica o dono (com o link) e todos
  os seguidores; em `VideoRejected`, notifica o dono com o motivo.
- **Como se conecta:**
  - **SQS** via AWSSDK.SQS: consome `notification-events`;
  - **RDS** via Npgsql + Dapper: banco `notification` (`follows`, `notifications`, inbox, outbox);
  - **HTTP:** `POST/DELETE/GET /follows`, `GET /notifications` e `POST /notifications/read`, chamados pelo `web`.
- **Não publica eventos:** é ponta final do fluxo.
- **Código:** [PostgresNotificationStore.cs](../services/notification/PostgresNotificationStore.cs),
  [NotificationEndpoints.cs](../services/notification/NotificationEndpoints.cs).

## Bibliotecas compartilhadas

Os serviços não repetem o código de mensageria e banco: cada linguagem tem uma biblioteca comum.

### `services/libs/go` (módulo `streamhub/libs`)

Usada por `video`, `scanner` e `importer` (via `replace => ../libs/go` no `go.mod`).

| Pacote | O que faz | Biblioteca externa |
|---|---|---|
| `contracts` | Structs dos eventos, com `Validate()` | — |
| `messaging` | Interface `Bus` (Publish/Consume) e o envelope. Implementações: `SQSBus` (publica no SNS, consome do SQS, renova a visibilidade enquanto processa) e `RabbitMQBus` (publisher confirms, `Reject(requeue)`) | aws-sdk-go-v2 (sns, sqs), **amqp091-go** |
| `postgres` | `Connect` (pool com novas tentativas), `InTx`, inbox `MarkProcessed`, outbox `Enqueue` e `RunOutboxRelay` | **pgx/v5** (`pgxpool`) |
| `storage` | Interface `Storage` (Put, Open, Move, Delete, SignedURL). Implementações: `S3` e `Local` (disco + URL assinada por HMAC) | aws-sdk-go-v2 (s3) |
| `config`, `httpserver` | Leitura de variáveis e servidor HTTP com desligamento gracioso | — |

### `services/libs/dotnet/StreamHub.Shared`

Usada por `quota` e `notification`.

| Peça | O que faz | Biblioteca externa |
|---|---|---|
| `ServiceSetup` | `AddStreamHub()`: registra logs, `NpgsqlDataSource`, o bus escolhido por `BROKER_DRIVER`, o relay do outbox e o health check | — |
| `SqsBus` / `RabbitMqBus` | Implementações de `IMessageBus` | **AWSSDK.SQS**, **AWSSDK.SimpleNotificationService**, **RabbitMQ.Client 7** (com `AutomaticRecoveryEnabled`) |
| `QueueConsumer` | `BackgroundService` que consome a fila e chama o `IMessageHandler` num escopo de DI por mensagem | — |
| `Messaging` / `OutboxRelay` | Inbox (`TryMarkProcessedAsync`), outbox (`EnqueueAsync`) e o relay | **Npgsql**, **Dapper** |
| `Envelope`, `Contracts` | Envelope e eventos em C# | `System.Text.Json` |

## Infraestrutura

### MiniStack (AWS emulada)

- **O que é:** o emulador [MiniStack](https://ministack.org) (`ministackorg/ministack:1.5.43`), que responde às APIs
  da AWS numa só porta, `:4566`. Os SDKs (Go, C#, Python) falam com ele como se fosse a AWS: só muda o endpoint
  (`AWS_ENDPOINT_URL=http://ministack:4566`) e as credenciais são fictícias (`test`/`test`).
- **Serviços usados:**

  | Serviço | O que vira na prática |
  |---|---|
  | **S3** | Objetos guardados no volume `objects`. Buckets `staging` e `videos` |
  | **SNS** | Um tópico por tipo de evento (`streamhub-VideoPublished` etc.), com as filas como assinantes |
  | **SQS** | 5 filas, cada uma com `-dlq` e `maxReceiveCount: 4` |
  | **RDS** | O MiniStack cria um contêiner **PostgreSQL 17** de verdade (label `ministack=rds`), com um banco e um usuário por serviço |
  | **ECS** | O MiniStack usa o **socket do Docker** (`/var/run/docker.sock`) para criar um contêiner por tarefa, a partir das imagens `streamhub-ministack/<serviço>:dev` |

- **Como os serviços se acham:** as tarefas ECS rodam em rede `bridge` e publicam portas no host (18080 a 18084).
  Um serviço chama outro por `host.docker.internal:<porta>` (por exemplo, `web` → `video` em
  `http://host.docker.internal:18081`). Para a AWS, todos usam `http://ministack:4566`. Já o navegador usa
  `http://localhost:4566` nas URLs pré-assinadas (`S3_PUBLIC_ENDPOINT`).

### provision (Python)

- **O que é:** script [provision.py](../infra/ministack/provision.py) num contêiner `python:3.13-slim`, com **boto3**
  (APIs AWS), **psycopg 3** (cria bancos e usuários no RDS) e o SDK **docker** (religa o contêiner do RDS depois de
  reiniciar a máquina).
- **O que faz:** roda a cada `docker compose up`, é idempotente e termina. Cria os buckets, tópicos, filas, DLQs e
  assinaturas, a instância RDS e os cinco bancos, e o cluster ECS com os seis services (registra uma task definition
  por serviço com o ambiente de cada um). Espera o `/health` de todos.
- **Outros usos:** `provision.py set <serviço> VAR=valor` (nova revisão da task definition) e
  `provision.py scale <serviço> N` (muda o `desiredCount`). Os roteiros de demonstração chamam esses comandos.

### autoscaler (Python)

- **O que é:** [scaler.py](../infra/ministack/scaler.py), mesma imagem do provision, rodando sem parar.
- **O que faz:** a cada 10 s, lê o tamanho da fila `scanner-scan-requested` (`GetQueueAttributes`) e ajusta o
  `desiredCount` do service ECS `scanner` entre 2 e 6 (uma tarefa a cada 5 mensagens). Reduz só depois de 60 s com a
  fila vazia.
- **Como se conecta:** boto3 → SQS e ECS do MiniStack.

### Imagens dos serviços

| Serviço | Build | Runtime |
|---|---|---|
| web | — | `php:8.3-apache` + extensões `pdo_pgsql`, `curl`, `mbstring`; dependências com Composer |
| video, scanner | `golang:1.26-alpine` | `alpine:3.22` |
| importer | `golang:1.26-alpine` | `debian:trixie-slim` + ffmpeg + yt-dlp + Deno |
| quota, notification | `dotnet/sdk:10.0` | `dotnet/aspnet:10.0` |

Todas têm `HEALTHCHECK` apontando para o `/health` do serviço.

## Ferramentas de demonstração e testes

| Peça | O que é | Como se conecta |
|---|---|---|
| [`scripts/demo/*.py`](../scripts/demo) | Roteiros F1–F8, teste de carga, `monitor.py` e `set_env.py`, em Python 3 | APIs dos serviços via `urllib` (com `X-User-Id`); filas via **boto3** (MiniStack) ou API HTTP do RabbitMQ (local); banco via `docker exec ... psql`; escala e variáveis via `docker exec` no autoscaler (`provision.py`) |
| [`services/tests/Dockerfile`](../services/tests/Dockerfile) | Testes de unidade em contêiner | Go `testing` (alvo `go-test`) e **xUnit** (alvo `dotnet-test`) |
| `services/web` | Testes do frontend | **PHPUnit 11** (`composer test`) e checagem PSR-12 (`composer check-style`) |
| [`scripts/check-spacing.py`](../scripts/check-spacing.py) | Confere a convenção de linhas em branco do projeto | — |

## Modo local: o que muda

Com `docker compose -f docker-compose.local.yml up --build`, o código é o mesmo e só mudam as variáveis de ambiente
(Strategy):

| Peça | MiniStack (padrão) | Local |
|---|---|---|
| Broker | SNS + SQS (`BROKER_DRIVER=sqs`) | **RabbitMQ 4** (`rabbitmq:4-management`): exchange topic `events`, quorum queues com `x-delivery-limit: 3` e DLQ, criados por [definitions.json](../infra/rabbitmq/definitions.json). Go usa **amqp091-go**; C#, **RabbitMQ.Client** |
| Banco | RDS (contêiner PostgreSQL 17 criado pelo MiniStack) | `postgres:17-alpine`, bancos criados por [init.sql](../infra/postgres/init.sql) |
| Storage | S3 (`STORAGE_DRIVER=s3`) | Volume `storage` montado em `/data` no `video` e no `scanner` (`STORAGE_DRIVER=local`). O `video` serve os arquivos em `/media/...` |
| Player | Baixa do S3 (`localhost:4566`) | Baixa do `video` (`localhost:8081/media/...`) |
| Antivírus | `eicar` | `random` (10% infectados) |
| Execução | Tarefas ECS | Contêineres do Compose; scanner com 2 réplicas fixas |
| Conexão entre serviços | `host.docker.internal:1808x` | Nomes do Compose (`http://video:8081`) |
