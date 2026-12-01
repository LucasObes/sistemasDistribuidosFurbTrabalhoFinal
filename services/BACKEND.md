# Arquitetura dos backends

Os serviços mantêm seus contratos HTTP, eventos e bancos próprios. Os pontos de composição
(`main.go` e `Program.cs`) escolhem os adapters externos e montam suas dependências.

## Go

- `video`: o `API` recebe `VideoRepository`, `VideoWorkflow` e `storage.Storage` por construtor.
  Consultas ficam no adapter `PostgresVideoRepository`; a saga conserva as escritas transacionais,
  o inbox, o outbox e os bloqueios de estado no mesmo fluxo.
- `importer`: o `Worker` recebe `ImportJobStore`, `Downloader`, `VideoUploader`, timeout e logger.
  `YTDLPDownloader` trata o processo externo e devolve progresso por callback, sem conhecer o banco.
  `HTTPVideoUploader` recebe um cliente HTTP substituível e preserva a chave de idempotência.
  A API usa um contrato de persistência separado do utilizado pelos jobs.
- `scanner`: o `Worker` recebe leitor de objetos, engine, publicador, logger e identificador da réplica.
  A publicação direta permanece permitida nesse serviço sem estado. Falha de publicação é devolvida
  ao consumidor para reentrega; falha de análise produz resultado `ERROR` (fail-closed).
- `libs/go`: configuração numérica validada, ciclo de vida HTTP compartilhado, interfaces de banco
  e transação. A espera inicial pelo PostgreSQL respeita cancelamento. Listagens e relay verificam
  erros de iteração antes de responder ou confirmar trabalho.

As interfaces são declaradas conforme a necessidade dos consumidores. Não há container de DI em Go:
as dependências são passadas explicitamente pelos construtores. `gofmt` define a formatação.
Storage, engines e mensageria continuam atrás das interfaces existentes.

O adaptador SNS/SQS é selecionado com `BROKER_DRIVER=sqs`, `AWS_REGION`, `AWS_ENDPOINT_URL`
(opcional na AWS real) e `SNS_TOPIC_PREFIX` (ARN até `streamhub-`, incluindo o hífen).
Os clientes AWS ficam nos adapters; o outbox conserva o envelope e o messageId em republicações.
Cada consumidor lê uma mensagem por vez, renova a visibilidade durante o trabalho e só a exclui
após o handler confirmar sua transação. Uma falha devolve a mensagem à fila após
`SQS_RETRY_DELAY_SECONDS` (padrão 3), e a fila aplica a DLQ pelo número de recebimentos; a
visibilidade é `SQS_VISIBILITY_SECONDS` (padrão 30; o MiniStack usa 10). No desligamento, a mensagem em processamento
é devolvida na hora. O long poll é curto (2 s) e, em Go, os clientes AWS têm prazo de resposta
(15 s no SQS/SNS, 30 s no S3) para não pendurar numa conexão morta. Filas lógicas com pontos são
convertidas para nomes SQS com hífens. O modo RabbitMQ continua sendo o padrão do código; o modo
da defesa (MiniStack) seleciona `sqs` no provisionamento.

## C# / .NET

- `Program.cs`: somente configuração, registros de DI, montagem dos endpoints e execução do host.
- `*Endpoints`: transporte HTTP, validação de entrada e encaminhamento para o store injetado.
- `*MessageHandler`: decodifica o contrato e direciona cada evento para a operação correspondente.
- `Postgres*Store`: consultas e operações transacionais. Inbox, efeito e outbox continuam atômicos.
- `NpgsqlDataSource` e broker: singleton, gerenciados e descartados pelo host.
- Stores e handlers: scoped. O consumidor singleton cria e descarta um escopo por entrega.
- `IOptions`: configuração do broker, fila e cota, com validação na inicialização.
- `SchemaInitializer`: prepara o banco antes dos consumidores e aceita o cancelamento do host.
- Health checks: verificam a conexão com o banco, preservando `/health` em JSON.

O `CancellationToken` da requisição ou entrega acompanha a conexão, os comandos Dapper e o commit.
Logs são recebidos por DI. Configuração e serviços não são resolvidos dentro das regras de negócio;
o uso de `IServiceProvider` fica na composição e na criação do escopo da mensagem.

## Concorrência e limites

As réplicas continuam coordenadas pelo PostgreSQL e pelo broker. A cota usa atualização atômica;
as transições da saga bloqueiam a linha e conferem seu estado; consumidores persistentes mantêm inbox
e outbox. Não foram introduzidos locks em memória para coordenar réplicas.

Essas garantias não significam processamento exatamente uma vez. O scanner pode repetir um scan,
e entregas concorrentes de uma importação podem repetir o download; a chave de idempotência evita
criar dois vídeos para a mesma importação. A movimentação/exclusão no storage continua sendo um
efeito externo à transação SQL e ainda pode precisar de reconciliação em falhas entre essas etapas.
Por isso a exclusão do staging na compensação tem prazo (10 s) e é best-effort: um storage fora do
ar não segura o lock do vídeo nem impede a rejeição.
As APIs internas continuam confiando nos headers de usuário encaminhados pelo web.

## Testes sem instalar SDKs na máquina

Na raiz do repositório, com Docker Desktop:

```powershell
docker build --target dotnet-test -f services/tests/Dockerfile services
docker build --target go-test -f services/tests/Dockerfile services
```

O alvo Go executa `go test -race` e `go vet` nos quatro módulos. O alvo .NET executa os testes dos
handlers e do isolamento/descarte dos escopos. Os testes Go cobrem rollback, cancelamento de startup,
contratos HTTP, resultados do scanner, retries de importação e encaminhamento da chave de idempotência.

Com SDKs locais, use `dotnet test services/tests/StreamHub.Tests/StreamHub.Tests.csproj` e execute
`go test ./...` e `go vet ./...` dentro de cada módulo (`libs/go`, `video`, `scanner`, `importer`).

## Integração

O script abaixo cria usuários internos de teste (identificadores aleatórios), envia arquivos pequenos,
publica um vídeo, verifica notificações, disputa 100 uploads por 10 vagas, rejeita os vídeos dessa disputa
para liberar a cota e verifica cinco entregas do mesmo evento. Ele exige uma stack de desenvolvimento
com scanner determinístico (`SCANNER_DRIVER=eicar`, `SCANNER_LATENCY_MS=0`). O script falha se uma
asserção divergir e espera a estabilização dos estados, em vez de assumir que alguns segundos bastam.

```powershell
pwsh scripts/test-backends.ps1
```

Para uma stack isolada, informe `-VideoUrl`, `-QuotaUrl`, `-NotificationUrl` e `-BrokerUrl`.
Use dados de teste: o script escreve nos serviços. Os roteiros manuais F1–F8 continuam no README principal.
