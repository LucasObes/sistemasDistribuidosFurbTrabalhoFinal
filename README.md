# StreamHub: plataforma de vídeos com quarentena

Trabalho final de Sistemas Distribuídos (FURB). Um usuário envia um vídeo. O vídeo fica em
**quarentena (staging)** até passar pela **análise de vírus** e pela **revisão humana**. Só então é
publicado em `/stream?id=<id>` e os **seguidores** do autor são notificados.

Para a apresentação, veja a [documentação técnica](docs/DOCUMENTACAO-TECNICA.md), o
[mapa de componentes](docs/COMPONENTES.md) e um documento por cenário de falha em [`docs/testes`](docs/testes).

## Como rodar (modo da defesa: AWS local com MiniStack)

Requer só Docker Desktop. Um único comando constrói as imagens, sobe o [MiniStack](https://ministack.org)
(AWS emulada, gratuita e sem conta), cria S3, SNS/SQS, RDS e o cluster ECS por script e executa os serviços
como tarefas ECS:

```powershell
docker compose up --build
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

**Modo local alternativo (RabbitMQ + Postgres em contêiner, sem nuvem):** `docker compose -f docker-compose.local.yml up --build`,
aplicação em http://localhost:8080 e RabbitMQ em http://localhost:15672 (streamhub / streamhub).

Roteiro rápido: crie dois usuários, A e B. Em *Usuários*, B segue A. A envia um vídeo em *Meus vídeos*.
Entre como `admin` em *Revisão* e aprove o vídeo. B recebe uma notificação com o link.

**Monitor visual para os testes de falha:** execute `pwsh scripts/start-monitor.ps1` no host Docker e abra
<http://127.0.0.1:18085>. Acompanha saúde, tarefas ECS, filas/DLQs, inbox/outbox, saga, S3 e consumo dos
contêineres enquanto os roteiros rodam em outro terminal. É uma ferramenta passiva de demonstração;
instruções e limites em [docs/MONITOR-APLICACAO.md](docs/MONITOR-APLICACAO.md).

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

No modo local, para usar S3 (emulado pelo [MiniStack](https://hub.docker.com/r/ministackorg/ministack)), rode o comando abaixo. Os
buckets são criados por [script](infra/ministack/create-buckets.sh):

```powershell
docker compose -f docker-compose.local.yml -f docker-compose.aws.yml up --build
```

Para adicionar um provedor novo, implemente a interface e inclua um `case` na factory (`FromEnv`).

## Requisitos de sistemas distribuídos (onde estão no código)

| # | Como foi feito | Código |
|---|---|---|
| **R1** At-least-once + idempotência | Cada consumidor grava o `messageId` em `processed_messages` **na mesma transação** do efeito. Os eventos são publicados via **outbox**, gravado na mesma transação da mudança de estado. | Go: `MarkProcessed`/`Enqueue` em [libs/go/postgres](services/libs/go/postgres/postgres.go) (usado por `video` e `importer`). C#: [Messaging.cs](services/libs/dotnet/StreamHub.Shared/Messaging.cs) |
| **R2** Concorrência | O recurso escasso é a cota. `UPDATE quotas SET used = used + 1 WHERE used < quota_limit` é atômico. Na saga, `SELECT … FOR UPDATE` checa o estado esperado. | `ReserveAsync` em [PostgresQuotaStore.cs](services/quota/PostgresQuotaStore.cs), `lockVideo` em [video/saga.go](services/video/saga.go) |
| **R3** API assíncrona | `POST /videos` responde **202** com o `id`. A página consulta o status a cada 3s. | `upload` em [video/api.go](services/video/api.go), [VideoController](services/web/src/controllers/VideoController.php), [videos.js](services/web/src/public/js/pages/videos.js) |
| **R4** Consumidores concorrentes | O `scanner` roda com 2 tarefas ECS (até 6, pelo autoescalador) na fila `scanner-scan-requested`, uma mensagem por vez. | [provision.py](infra/ministack/provision.py), [scaler.py](infra/ministack/scaler.py) |
| **R5** Dependência instável | O decorator `Unstable` envolve o antivírus: `SCANNER_LATENCY_MS` ± `SCANNER_LATENCY_JITTER_MS` (tempo de análise sorteado), `SCANNER_FAIL_RATE`, `SCANNER_INFECTED_RATE`. | [scanner/engine/engines.go](services/scanner/engine/engines.go) |
| **R6** Reconexão | Os consumidores SQS refazem a conexão em laço (com prazo de resposta, para não pendurar numa conexão morta). Enquanto o broker está fora, o outbox guarda os eventos. No RabbitMQ: laço de reconexão (Go) e `AutomaticRecoveryEnabled` (C#). | [sqs.go](services/libs/go/messaging/sqs.go), [SqsBus.cs](services/libs/dotnet/StreamHub.Shared/SqsBus.cs), [rabbitmq.go](services/libs/go/messaging/rabbitmq.go), [RabbitMqBus.cs](services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs) |

**Ordenação (R4):** com réplicas, não há garantia de ordem entre mensagens. Por isso, apenas o `video`
muda o estado do vídeo, e toda transição confere o estado atual. Mensagens fora de ordem ou atrasadas
(por exemplo, um resultado de scan que chega depois do timeout) são descartadas e registradas no log.

**Mensagens venenosas:** no SQS, a mensagem só é apagada depois que o handler confirma a transação. Em caso de
falha, ela volta para a fila após 3 s (`ChangeMessageVisibility`), e a fila a manda para `<fila>-dlq` no 4º
recebimento (`maxReceiveCount`). Durante um processamento longo, a visibilidade (10 s) é renovada. No RabbitMQ, as
filas são *quorum queues* com `x-delivery-limit: 3` e o consumidor faz `basic.reject(requeue)` (desde o RabbitMQ 4.3,
`nack` não conta para o limite). Topologias: [provision.py](infra/ministack/provision.py) e
[definitions.json](infra/rabbitmq/definitions.json).

## Cenários de falha (demonstração)

Os roteiros ficam em `scripts/demo`, em Python 3 (o modo MiniStack precisa do `boto3`:
`pip install -r scripts/demo/requirements.txt`). O mesmo roteiro roda nos dois modos: sem flag usa o MiniStack (modo
da defesa) e com `--local` usa a stack RabbitMQ. Cada cenário tem um documento explicativo em
[`docs/testes`](docs/testes). Cada um:

1. provoca a falha de verdade (troca variáveis, mata réplica, derruba o broker...);
2. confere o resultado pela API, pelos logs e por SQL, imprimindo `[OK]` ou `[FALHOU]`;
3. desfaz a falha, mesmo se algo der errado;
4. roda a **checagem de sobrevivência**: serviços saudáveis, filas e outbox vazios e um upload novo completando a saga.

Termina com código 1 se alguma verificação falhar. O topo de cada arquivo explica a falha e **como conferir no
sistema** (filas SQS ou RabbitMQ, SQL, logs, `docker stats`). `python scripts/demo/run_all.py [--local]` roda os oito.

| # | Roteiro | O que observar |
|---|---|---|
| **F1** Compensação | `f1_compensation.py` | Antivírus com 100% de falha: vídeo `REJECTED` (`SCAN_ERROR`) sem passar por `IN_REVIEW`, arquivo apagado da quarentena, cota reservada e devolvida, dono notificado e a linha do tempo da saga no banco |
| **F2** Serviço morre | `f2_kill_consumer.py` | `docker kill` na réplica do scanner que começou o scan: a mensagem volta para a fila (RabbitMQ: sem ack; SQS: após a visibilidade de 10 s), outra réplica termina o scan e há uma única transição para `IN_REVIEW` |
| **F3** Duplicata | `f3_duplicates.py` | 5 publicações do mesmo `messageId` geram 1 notificação. O inbox tem uma linha e os logs mostram `duplicate … ignored` 4 vezes |
| **F4** Venenosa | `f4_poison.py` | Logs `attempt=1..4`, depois as mensagens vão para a DLQ (`*.dlq` / `*-dlq`). Uma mensagem válida publicada em seguida é processada normalmente |
| **F5** Corrida | `f5_concurrency.py` | 100 uploads simultâneos do mesmo usuário (cota 10): **exatamente 10** reservas, 90 `REJECTED_QUOTA` e `used=10` |
| **F6** Broker fora | `f6_broker_down.py` | Broker fora por 30 s (MiniStack: o emulador sai da rede; local: `docker compose -f docker-compose.local.yml stop rabbitmq`). Uma revisão (e, no local, um upload 202) feita nesse intervalo fica no `outbox`. Quando o broker volta, os serviços reconectam sozinhos, sem reinício, o outbox drena e a cota é devolvida |
| **F7** Resposta tardia | `f7_late_response.py` | Timeout de 3 s com o scanner congelado (`docker pause`): `REJECTED` (`SCAN_TIMEOUT`) com compensação. O resultado que chega depois é descartado (`late or duplicate scan result discarded`) |
| **F8** Escala | `f8_scale.py` | O scanner sobe para 3 réplicas (MiniStack: `desiredCount` do ECS; local: `--scale scanner=3`), que dividem 9 scans, e volta a 2. A escala automática pela fila aparece no `load_test.py`. Contagem de scans por réplica no banco e nenhum vídeo passa duas vezes por `IN_REVIEW` |

Ferramentas de apoio em `scripts/demo`:

- `monitor.py [--local] [--cpu]`: painel no terminal com filas, DLQs, réplicas do scanner e CPU. Deixe num
  segundo terminal durante os roteiros.
- `set_env.py [--local] <serviço> VAR=valor`: provoca falhas à mão (R5), por exemplo
  `python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1`. No MiniStack, cada troca é uma nova revisão da task
  definition, sem reiniciar os demais serviços; no local, `docker compose -f docker-compose.local.yml up -d <serviço>`
  volta ao padrão.
- `load_test.py [--local] [--rate 3] [--duration 60] [--skip-scale-in]`: teste de carga (ver abaixo).

Arquivo infectado de verdade: o antivírus padrão do modo MiniStack é o `eicar`, então um arquivo com a assinatura
de teste EICAR é recusado (`VIRUS_FOUND`). No modo local, o antivírus sorteia vírus em 10% dos uploads
(`SCANNER_INFECTED_RATE`).

**F6 e a "queda do MiniStack":** o MiniStack também emula o ECS e o RDS e, ao ser parado, remove as tarefas e o
PostgreSQL que criou. Isso equivale a derrubar a região inteira, não só o broker. Por isso a F6 corta apenas a rede
do emulador (e, com ela, o S3: no MiniStack só a revisão acontece durante a queda). Se o professor pedir a queda
total, a recuperação é rodar de novo `docker compose up -d`: o RDS volta do volume
persistido, com os dados intactos, e o outbox drena o que ficou pendente.

Para ver o estado nos bancos (RDS): `docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select status, count(*) from videos group by 1"`
(bancos disponíveis: `accounts`, `video`, `quota`, `notification`, `importer`). No modo local:
`docker compose -f docker-compose.local.yml exec postgres psql -U postgres -d video -c "..."`.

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
docs/                 Documentação técnica, componentes e um documento por cenário de falha (docs/testes)
infra/                Postgres (bancos por serviço), RabbitMQ (filas/DLQs), MiniStack (buckets)
scripts/demo/         Roteiros F1–F8 (MiniStack e --local), monitor e teste de carga, em Python
scripts/              Subir/parar o MiniStack, testes de integração e checagem de espaçamento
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

## Teste de carga e autoescala

`python scripts/demo/load_test.py [--local] --rate 3 --duration 60` envia uploads num ritmo fixo (no máximo
10 por usuário de teste, para a cota não barrar) e mostra a cada 3 s: envios, latência HTTP, fila do scanner,
DLQ, réplicas e status das sagas. Os vídeos que chegam à revisão são reprovados (limpeza). No fim imprime vazão,
latências p50/p95 e os picos de fila e de réplicas.

- O upload continua respondendo 202 em milissegundos mesmo com a fila crescendo (o trabalho é assíncrono).
- O antivírus demora `SCANNER_LATENCY_MS` ± `SCANNER_LATENCY_JITTER_MS` (padrão 2 s ± 1,5 s) por análise; aumente
  com `set_env.py` para a fila crescer mais rápido.
- Local (`--local`): 2 réplicas fixas, sem autoescala; com carga acima da capacidade, a fila cresce e parte dos vídeos expira (`SCAN_TIMEOUT`).
- MiniStack: o controlador de escala ([scaler.py](infra/ministack/scaler.py)) sobe o scanner até 6 tarefas (alvo de
  5 mensagens por tarefa) e volta para 2 depois de 60 s seguidos de fila vazia (`SCANNER_SCALE_IN_SECONDS`). O teste
  espera essa redução antes do resumo (`--skip-scale-in` pula); rodar de novo antes disso já começa com mais réplicas. Acompanhe com
  `python scripts/demo/monitor.py --cpu` e `docker compose logs -f autoscaler`.

## Checklist técnico em PDF

O inventário de URLs/URIs e portas, a implementação atual e as pendências dos requisitos do trabalho
estão em [output/pdf/Checklist_StreamHub_URLs_e_Requisitos.pdf](output/pdf/Checklist_StreamHub_URLs_e_Requisitos.pdf).
O documento é um retrato da revisão de 22/11/2026 e distingue implementação, testes executados e
cenários ainda pendentes. O conteúdo e a geração ficam em `scripts/build-project-checklist.py`
(requer ReportLab e fontes Arial do Windows); atualize as evidências antes de gerar uma nova versão.

O espaçamento do código próprio pode ser conferido com `python scripts/check-spacing.py`.
Use `python scripts/check-spacing.py --fix` para aplicar a convenção de linhas em branco, seguido
dos verificadores de cada linguagem.
