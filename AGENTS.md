# AGENTS.md — guia para agentes de IA

StreamHub: plataforma de vídeo feita como trabalho final de Sistemas Distribuídos (FURB). Um usuário envia
um vídeo, que fica em quarentena até passar pela análise de vírus e pela revisão humana. Depois disso ele é
publicado em `/stream?id=<id>` e os seguidores do autor são notificados. Visão geral, diagramas e roteiro de
demo estão no [README.md](README.md). Leia-o antes de mudanças grandes.

## Princípios (do dono do projeto)

- **É um demo acadêmico.** Prefira o simples de entender a tratar todo edge case.
- **Linguagens:** só PHP, Go e C#, tudo em Docker.
- **Microsserviços onde fizer sentido, monolito onde for mais prático.** Exemplo: a moderação mora dentro do `video`.
- **Recursos externos ficam atrás de uma interface (Strategy), escolhida por variável de ambiente.** Vale para
  storage, antivírus e broker. O padrão é sempre local (volume, engine aleatória, RabbitMQ em contêiner). Nunca
  acople código a um provedor específico.
- **Player de vídeo:** use o Video.js. Não implemente um player do zero.
- **Idioma:** textos de UI, comentários, README e mensagens ao usuário em **português**. Logs e identificadores de
  código ficam em inglês.
- **Git:** não faça commit nem push sem pedido explícito.

## Requisitos do professor (não quebre)

- **≥ 4 microsserviços**, com comunicação **assíncrona** via RabbitMQ.
- O modo AWS local autorizado usa SNS/SQS no lugar do RabbitMQ, preservando os contratos e inbox/outbox.
- **Envelope comum** em toda mensagem, documentado em `contracts/`.
- **Health check** em todo serviço.
- **Sobe com um único `docker compose up --build`** (modo da defesa: `docker compose -f docker-compose.ministack.yml up --build`).
- **Requisitos R1–R6 e cenários de falha F1–F8:** a tabela no README aponta onde cada um está no código. Se mover
  código, atualize essas referências.

## Mapa do repositório

| Caminho | O quê |
|---|---|
| `services/web` | PHP 8.3 + Yii2 + Apache. Controllers, formulários, views e clientes HTTP com DI. Configuração em `src/config`, integrações em `src/services` e `src/http`. Banco `accounts`. Guia em [services/web/README.md](services/web/README.md). |
| `services/video` | Go. Upload (202), **saga orquestrada** ([saga.go](services/video/saga.go)), revisão, serve a mídia local. Aceita o header `Idempotency-Key` no `POST /videos`. |
| `services/scanner` | Go, sem estado, N réplicas competindo na fila. Engines em `scanner/engine` (`random`, `eicar`, `clamav`, decorator `Unstable`). |
| `services/importer` | Go. Importa do YouTube com yt-dlp + ffmpeg (+ deno) e faz `POST /videos` em nome do usuário. |
| `services/loadtest` | Ferramenta Go de carga/observação, fora do ECS. Painel em :18085, cliente HTTP injetado, métricas ECS/SQS/Docker e assets separados. Guia no README do serviço. |
| `services/quota` | C# (.NET 10, minimal API). Cota de vídeos por usuário. |
| `services/notification` | C#. Quem segue quem e as notificações. |
| `services/libs/go` | Módulo `streamhub/libs`: `contracts` (eventos), `messaging` (Bus/RabbitMQ), `postgres` (Connect, InTx, inbox `MarkProcessed`, outbox `Enqueue` + relay), `storage` (local/S3). |
| `services/libs/dotnet/StreamHub.Shared` | Equivalente em C#: envelope, contratos, bus, inbox/outbox. |
| `contracts/` | JSON Schemas do envelope e de cada evento, mais a tabela produtor → consumidor → fila. |
| `infra/` | `postgres/init.sql` (um banco e um usuário por serviço), `rabbitmq/definitions.json` (filas, DLQs, bindings), MiniStack. |
| `scripts/` | Testes de falha F3, F4 e F5 do modo RabbitMQ (PowerShell 7). Em `scripts/ministack`, os roteiros F1–F8 do modo MiniStack e `set-env.ps1`. |
| `docker-compose.aws.yml` | Override que troca o storage para S3 (MiniStack). |
| `docker-compose.ministack.yml` | **Modo da defesa.** Ambiente AWS local completo: S3, RDS, SNS/SQS e ECS, com um único `docker compose -f docker-compose.ministack.yml up --build`. Provisionamento em `infra/ministack/provision.py` (também `set`/`scale`); detalhes em `infra/ministack/README.md`. |

## Espaçamento em todo o código próprio

- Separe com uma linha em branco a instrução seguinte ao fechamento de função ou bloco.
- Separe estruturas de controle (`if`, `foreach`, `for`, `switch`, `match`, `try` etc.) das
  atribuições e instruções anteriores. A convenção vale também para backends e scripts.
- Preserve unidos `else`/`elseif`, `catch`/`finally`, os fechamentos externos e as cadeias de chamadas.
- Não altere dependências, arquivos gerados, conteúdo de strings ou HTML emitido pelas views.
- Confira com `python scripts/check-spacing.py`; use `--fix` para aplicar os ajustes de espaços.
- Mantenha também os formatadores e verificadores de cada linguagem (gofmt, PSR-12 etc.).

## Padrões obrigatórios de mensageria

- **Publicação:** sempre via **outbox**, na mesma transação da mudança de estado. Em Go é `postgres.Enqueue`; em
  C# é o `Messaging`. Nunca chame `bus.Publish` direto de dentro de uma regra de negócio. A exceção é o scanner,
  que não tem estado nem banco.
- **Consumo:** **inbox** com `postgres.MarkProcessed(messageId)` na mesma transação do efeito. Toda transição da
  saga usa `UPDATE ... WHERE status = <esperado>`, a guarda de estado contra mensagens duplicadas, atrasadas ou
  fora de ordem.
- **Erros:**
  - Handler que retorna erro → `basic.reject(requeue)` → DLQ após o `x-delivery-limit`.
  - Payload inválido → `messaging.ErrInvalidPayload`.
  - No RabbitMQ 4.3, `nack` **não** conta para o limite. Use `reject`.
  - No SQS, falha = `ChangeMessageVisibility` curto (a fila conta os recebimentos e manda para a `-dlq`); a
    mensagem só é apagada após o commit. Chamadas AWS em Go têm prazo de resposta; não remova.
- **Efeito externo (S3) dentro de transação:** sempre com prazo e, na compensação, best-effort.
- **Routing key = tipo do evento**, publicado no exchange topic `events`.

## Checklists

**Novo evento:**
1. Defina o struct + `Validate()` em `libs/go/contracts/events.go` (e/ou em `Contracts.cs`).
2. Crie o schema em `contracts/events/<Tipo>.schema.json` e adicione a linha na tabela de `contracts/README.md`.
3. Em `infra/rabbitmq/definitions.json`:
   - binding `events` → fila;
   - se a fila for nova, crie-a como quorum (`x-delivery-limit: 3`, DLX `dlx`), mais a `.dlq` e o binding `dlx` → dlq.

**Novo serviço:**
1. Banco em `infra/postgres/init.sql`.
2. Serviço no `docker-compose.yml`, com healthcheck e `depends_on` com `service_healthy`.
3. Se o web chamar o serviço, registre seu endpoint em `services/web/src/config/common.php` e crie o cliente em `src/services`.
4. Atualize o README: diagrama, tabela de serviços e lista de bancos.

**Novo provedor externo:** implemente a interface existente (`storage.Storage`, `engine.Engine`, `messaging.Bus`)
e selecione-o no `NewFromEnv` correspondente via variável de ambiente.

## Comandos

```powershell
docker compose up -d --build                       # tudo
docker compose up -d --build video importer        # só o que mudou
docker compose logs -f video                       # logs (procure correlationId)

# Compilar Go localmente (cada serviço é um módulo; libs via replace => ../libs/go)
cd services\video; go build -o NUL .; go vet .
cd services\libs\go; go build ./...               # depois de mexer nas libs, recompile video, scanner e importer

# C#
dotnet build services\quota\Quota.csproj

# Testes de falha (com a stack rodando)
pwsh scripts\f3-duplicates.ps1; pwsh scripts\f4-poison.ps1; pwsh scripts\f5-concurrency.ps1

# Modo MiniStack (defesa): sobe tudo; roteiros F1–F8; troca de variável de um service ECS
docker compose -f docker-compose.ministack.yml up -d --build
pwsh scripts\ministack\f1-compensation.ps1        # ... f2 a f8
pwsh scripts\ministack\set-env.ps1 scanner SCANNER_FAIL_RATE=1
```

| Recurso | Modo local (RabbitMQ) | Modo MiniStack (defesa) |
|---|---|---|
| web | `:8080` (admin/admin é avaliador) | `:18080` |
| video | `:8081` | `:18081` |
| quota | `:8082` | `:18082` |
| notification | `:8083` | `:18083` |
| importer | `:8084` | `:18084` |
| Broker | RabbitMQ UI `:15672` (streamhub/streamhub) | SNS/SQS em `:4566` |
| Postgres | `:5432`. Superusuário postgres/postgres; cada banco tem usuário e senha iguais ao nome. | RDS: contêiner `ministack-rds-*` na rede `streamhub-ministack` (mesmos usuários) |

SQL rápido: `docker compose exec -T postgres psql -U postgres -d video -c "select id,title,status from videos"`.
No MiniStack: `docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "..."`.

O web tem testes PHPUnit: `cd services/web`, `composer install`, `composer test` e `composer check-style`.
Para os fluxos distribuídos, valide de ponta a ponta com a stack rodando, usando a API com os headers
`X-User-Id`/`X-User-Name`, a UI ou os scripts acima.

### Padrões do web

- PSR-12 em PHP; dependências de serviços e repositórios por construtor, registradas no container Yii2.
- Use constantes para status de vídeo/importação e códigos HTTP; não repita strings ou números nas validações.
- Separe por uma linha em branco as instruções após o fechamento de blocos e as estruturas de controle
  (`if`, `foreach`, `match`, etc.) que vêm após atribuições ou outras instruções. Preserve unidos `else`/`elseif`,
  `catch`/`finally` e o fechamento de blocos externos.
- Views só apresentam dados; chamadas HTTP e SQL ficam fora dos templates.
- jQuery vem de `yii\web\YiiAsset`; não carregue outra cópia por CDN.
- JS em `src/public/js/components` ou `src/public/js/pages`; CSS em `src/public/css`.
- Registre arquivos via `AssetBundle` em `src/assets`; não adicione scripts, estilos ou handlers inline às views.
- Formulários usam os helpers Yii2 e CSRF; alterações de estado usam POST (incluindo logout).

## Pegadinhas conhecidas

### Padrões dos backends

- Leia [services/BACKEND.md](services/BACKEND.md) antes de alterar composição ou limites transacionais.
- Go: dependências explícitas por construtor e interfaces pequenas junto dos consumidores; use `gofmt` e `go vet`.
- Go: configuração de ambiente no `main`; processos externos e HTTP ficam em adapters substituíveis.
- C#: namespaces por serviço, endpoints sem SQL, stores transacionais e handlers de eventos separados.
- C#: opções tipadas e validadas, handlers/stores scoped e um escopo de DI por entrega no consumidor singleton.
- Propague cancelamento nas chamadas de I/O; não quebre a atomicidade entre inbox, estado e outbox.
- Testes em Docker: `services/tests/Dockerfile`, alvos `go-test` e `dotnet-test`.

### Operação

- **`init.sql` e `definitions.json` só são lidos na criação do volume ou no boot:**
  - Banco novo num volume existente: crie à mão com `psql -U postgres`.
  - Fila nova: `docker compose restart rabbitmq`.
- **MiniStack:**
  - Não fixe `hostname` no serviço `ministack` (o ECS descobre a rede das tarefas pelo hostname).
  - Parar o MiniStack remove as tarefas ECS e o PostgreSQL do RDS; recupere com
    `docker compose -f docker-compose.ministack.yml up -d` (dados voltam do volume). Encerre com `scripts/stop-ministack.ps1`.
- **Autenticação:** é feita só pelo web (sessão PHP). Os serviços internos confiam nos headers `X-User-Id` e
  `X-User-Name`. Não exponha esse padrão como se fosse seguro.
- **Mídia:**
  - No storage local, `video` grava em `/data/staging/<id>.<ext>` e `/data/videos/<id>.<ext>` (volume `storage`).
  - O navegador baixa o vídeo por URL assinada direto do `video` (porta 8081) ou do S3.
  - Trocar de storage **não** migra os arquivos.
- **Importer:**
  - Vídeos na qualidade máxima podem vir em AV1/VP9, que pode não tocar no Safari.
  - Se o YouTube quebrar o download, rebuild da imagem do importer (baixa o yt-dlp mais recente).
- **PowerShell 7:**
  - `Invoke-RestMethod` devolve array JSON como um único objeto: use `@((...))`.
  - Para JSON no corpo da requisição, prefira `Invoke-RestMethod ... -Body (ConvertTo-Json)` a `curl.exe -d`.
  - Em `go mod edit`, coloque as flags entre aspas.
- **`PROJETO.md`:** é um rascunho antigo da ideia e pode divergir (ex.: linguagens). A fonte da verdade é o código
  e o README.
