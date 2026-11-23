# StreamHub: plataforma de vídeos com quarentena

Trabalho final de Sistemas Distribuídos (FURB). Um usuário envia um vídeo. O vídeo fica em
**quarentena (staging)** até passar pela **análise de vírus** e pela **revisão humana**. Só então é
publicado em `/stream?id=<id>` e os **seguidores** do autor são notificados.

## Como rodar (modo da defesa: AWS local com MiniStack)

Requer só Docker Desktop. Um único comando constrói as imagens, sobe o [MiniStack](https://ministack.org)
(AWS emulada, gratuita e sem conta), cria S3, SNS/SQS, RDS e o cluster ECS por script e executa os serviços
como tarefas ECS:

```powershell
docker compose -f docker-compose.ministack.yml up --build
```

O primeiro build leva alguns minutos. A stack está pronta quando o serviço `provision` imprime
`MiniStack ready`.

| O quê | Onde |
|---|---|
| Aplicação | http://localhost:18080 (avaliador: **admin / admin**) |
| APIs | vídeo `:18081`, cota `:18082`, notificações `:18083`, importação `:18084` |
| APIs AWS (MiniStack) | http://localhost:4566 |
| Vídeo público | `http://localhost:18080/stream?id=<id>` (também `/page/stream?id=<id>`) |

Para encerrar, use `pwsh scripts/stop-ministack.ps1`: só `docker compose down` não para as tarefas ECS nem o
PostgreSQL criados pelo MiniStack. Detalhes e limites em [infra/ministack/README.md](infra/ministack/README.md).

**Modo local alternativo (RabbitMQ + Postgres em contêiner, sem nuvem):** `docker compose up --build`,
aplicação em http://localhost:8080 e RabbitMQ em http://localhost:15672 (streamhub / streamhub).

Roteiro rápido: crie dois usuários, A e B. Em *Usuários*, B segue A. A envia um vídeo em *Meus vídeos*.
Entre como `admin` em *Revisão* e aprove o vídeo. B recebe uma notificação com o link.

## Arquitetura

Modo da defesa (AWS local). Os serviços rodam como tarefas ECS, trocam eventos por SNS/SQS, guardam os
arquivos no S3 e usam um banco por serviço numa instância RDS PostgreSQL:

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

Modo local alternativo (mesmo código, outras estratégias por variável de ambiente):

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
| Mensageria | `Bus` ([bus.go](services/libs/go/messaging/bus.go)), `IMessageBus` ([IMessageBus.cs](services/libs/dotnet/StreamHub.Shared/IMessageBus.cs)) | `rabbitmq` (padrão), `sqs` (SNS/SQS: [sqs.go](services/libs/go/messaging/sqs.go), [SqsBus.cs](services/libs/dotnet/StreamHub.Shared/SqsBus.cs)) | `BROKER_DRIVER` |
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
| **R4** Consumidores concorrentes | O `scanner` roda com 2 tarefas ECS (até 6, pelo autoescalador) na fila `scanner-scan-requested`, uma mensagem por vez. | [provision.py](infra/ministack/provision.py), [scaler.py](infra/ministack/scaler.py) |
| **R5** Dependência instável | O decorator `Unstable` envolve o antivírus: `SCANNER_LATENCY_MS`, `SCANNER_FAIL_RATE`, `SCANNER_INFECTED_RATE`. | [scanner/engine/engines.go](services/scanner/engine/engines.go) |
| **R6** Reconexão | Os consumidores SQS refazem a conexão em laço (com prazo de resposta, para não pendurar numa conexão morta). Enquanto o broker está fora, o outbox guarda os eventos. No RabbitMQ: laço de reconexão (Go) e `AutomaticRecoveryEnabled` (C#). | [sqs.go](services/libs/go/messaging/sqs.go), [SqsBus.cs](services/libs/dotnet/StreamHub.Shared/SqsBus.cs), [rabbitmq.go](services/libs/go/messaging/rabbitmq.go), [RabbitMqBus.cs](services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs) |

**Ordenação (R4):** com réplicas, não há garantia de ordem entre mensagens. Por isso, apenas o `video`
muda o estado do vídeo, e toda transição confere o estado atual. Mensagens fora de ordem ou atrasadas
(por exemplo, um resultado de scan que chega depois do timeout) são descartadas e registradas no log.

**Mensagens venenosas:** no SQS, a mensagem só é apagada depois que o handler confirma a transação. Em caso de
falha, ela volta para a fila após 3 s (`ChangeMessageVisibility`), e a fila a manda para `<fila>-dlq` no 4º
recebimento (`maxReceiveCount`). Durante um processamento longo, a visibilidade (30 s) é renovada. No RabbitMQ, as
filas são *quorum queues* com `x-delivery-limit: 3` e o consumidor faz `basic.reject(requeue)` (desde o RabbitMQ 4.3,
`nack` não conta para o limite). Topologias: [provision.py](infra/ministack/provision.py) e
[definitions.json](infra/rabbitmq/definitions.json).

## Cenários de falha (demonstração)

Os roteiros usam PowerShell 7 (`pwsh`) e rodam com a stack MiniStack no ar. Cada um provoca a falha, mostra o
resultado pela API, pelos logs das tarefas ECS e por consultas SQL no RDS, e depois desfaz a configuração. Os
parâmetros de falha (R5) mudam em execução com uma nova revisão da task definition, sem reiniciar os demais
serviços: `pwsh scripts/ministack/set-env.ps1 scanner SCANNER_FAIL_RATE=1`.

| # | Roteiro | O que observar |
|---|---|---|
| **F1** Compensação | `pwsh scripts/ministack/f1-compensation.ps1` | Antivírus com 100% de falha: vídeo `REJECTED` (`SCAN_ERROR`), arquivo apagado do S3, cota reservada e devolvida, dono notificado e a linha do tempo da saga no banco |
| **F2** Serviço morre | `pwsh scripts/ministack/f2-kill-consumer.ps1` | `docker kill` na tarefa do scanner que começou o scan: a mensagem reaparece no SQS após a visibilidade (30 s), outra réplica analisa e há uma única transição para `IN_REVIEW` |
| **F3** Duplicata | `pwsh scripts/ministack/f3-duplicates.ps1` | 5 publicações do mesmo `messageId` geram 1 notificação. O inbox tem uma linha e os logs mostram `duplicate … ignored` |
| **F4** Venenosa | `pwsh scripts/ministack/f4-poison.ps1` | Logs `attempt=1..4`, depois a mensagem vai para `*-dlq`. Uma mensagem válida publicada em seguida é processada normalmente |
| **F5** Corrida | `pwsh scripts/ministack/f5-concurrency.ps1` | 100 uploads simultâneos do mesmo usuário (cota 10): **exatamente 10** reservas e 90 `REJECTED_QUOTA` |
| **F6** Broker fora | `pwsh scripts/ministack/f6-broker-down.ps1` | O MiniStack sai da rede por 30 s. Uma revisão feita nesse intervalo grava `VideoRejected` no outbox. Quando o broker volta, os consumidores reconectam sozinhos, o outbox drena e a cota é devolvida |
| **F7** Resposta tardia | `pwsh scripts/ministack/f7-late-response.ps1` | Scan de 15 s com timeout de 6 s: `REJECTED` (`SCAN_TIMEOUT`) com compensação. O resultado que chega depois é descartado (`late or duplicate scan result discarded`) |
| **F8** Escala | `pwsh scripts/ministack/f8-scale.ps1` | 3 tarefas do scanner dividem os scans (contagem por réplica no banco) e nenhum vídeo passa duas vezes por `IN_REVIEW` |

Arquivo infectado de verdade: o antivírus padrão do modo MiniStack é o `eicar`, então um arquivo com a assinatura
de teste EICAR é recusado (`VIRUS_FOUND`).

**F6 e a "queda do MiniStack":** o MiniStack também emula o ECS e o RDS e, ao ser parado, remove as tarefas e o
PostgreSQL que criou. Isso equivale a derrubar a região inteira, não só o broker. Por isso a F6 corta apenas a rede
do emulador. Se o professor pedir a queda total, a recuperação é rodar de novo
`docker compose -f docker-compose.ministack.yml up -d`: o RDS volta do volume persistido, com os dados intactos,
e o outbox drena o que ficou pendente.

### Modo local (RabbitMQ)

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

## Nuvem (MiniStack)

O modo da defesa consome quatro categorias de serviços AWS, emulados pelo MiniStack e criados por script
([provision.py](infra/ministack/provision.py)), nunca à mão:

| Categoria | Serviço | Por que ele |
|---|---|---|
| Mensageria | **SNS + SQS** | SNS faz o fan-out de um evento para vários interessados (ex.: `VideoPublished` → notification e quota); cada consumidor tem a sua fila SQS com DLQ, visibilidade e reentrega |
| Banco de dados | **RDS PostgreSQL** | Transações ACID para inbox, outbox e guardas de estado da saga na mesma transação; um banco e um usuário por serviço |
| Armazenamento de objetos | **S3** | Quarentena (`staging`) separada dos vídeos aprovados (`videos`); o navegador baixa por URL pré-assinada, sem passar pelos serviços |
| Computação | **ECS** | Cada serviço é uma task definition; o scanner escala de 2 a 6 tarefas pelo tamanho da fila |

Endpoints, credenciais e nomes de filas vêm de variáveis de ambiente. Para a AWS real, basta trocar
`AWS_ENDPOINT_URL` e as credenciais, sem mudar o código.

## Estrutura

```
contracts/            JSON Schemas do envelope e dos eventos
infra/                Postgres (bancos por serviço), RabbitMQ (filas/DLQs), MiniStack (buckets)
scripts/ministack/    Roteiros F1–F8 do modo MiniStack (modo da defesa)
scripts/              Roteiros F3, F4, F5 do modo local (RabbitMQ)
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
