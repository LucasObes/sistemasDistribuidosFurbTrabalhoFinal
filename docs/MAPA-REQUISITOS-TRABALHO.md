# StreamHub: onde cada requisito do trabalho se aplica

Referência: **Trabalho Final - Quarta.docx**, fornecido pelo professor. Estado revisado em **24/11/2026**.
Este mapa relaciona enunciado, arquitetura, código, roteiro de demonstração e apresentação.
Os slides seguem [apresentacao.md](apresentacao.md) e [TOPICOS-APRESENTACAO.md](TOPICOS-APRESENTACAO.md).

**Como ler:** “implementado” significa mecanismo identificado no código. Não significa que todos os
cenários tenham sido reexecutados. Os resultados e limites da revisão estão em
[REVISAO-PROJETO-2026-11-24.md](REVISAO-PROJETO-2026-11-24.md).

## 1. Tema e registro

| Exigência | Aplicação no StreamHub | Onde demonstrar / situação |
|---|---|---|
| Tema próprio e registrado antes do código; sem tema repetido ou o exemplo IngressoJá | Plataforma de vídeos com quarentena, cota, análise e revisão humana | Slides 1 e 4. Confirmar com a equipe a aprovação e a data de registro; o repositório não comprova a entrega ao professor |
| Registro de meia página: nome, integrantes, linguagens, provedor e fluxo | Nome StreamHub; Lucas, Jhonathan, Vitor e Rafael; PHP/Go/C#; MiniStack | [apresentacao.md](apresentacao.md) e [documentação técnica](DOCUMENTACAO-TECNICA.md) fornecem os dados; confirmar o documento efetivamente entregue |
| Transação distribuída com compensação em pelo menos dois serviços | video coordena; quota reserva uma vaga; rejeição devolve cota e remove staging, com aviso ao dono | [saga.go](../services/video/saga.go), `reject`; [PostgresQuotaStore.cs](../services/quota/PostgresQuotaStore.cs), `ReleaseAsync`. Slides 12–16; F1 |
| Dependência lenta ou instável simulada | Análise do scanner com latência, jitter e falha configuráveis | [engines.go](../services/scanner/engine/engines.go), `Unstable`. Slides 29–31; R5/F1/F7 |
| Evento publicado uma vez com dois ou mais interessados | VideoPublished e VideoRejected são enviados para quota e notification por SNS | [contracts/README.md](../contracts/README.md), `ROUTES` em [provision.py](../infra/ministack/provision.py). Slides 14 e 21 |

## 2. Arquitetura, linguagens e dados

| Exigência | Onde se aplica | Evidência e ressalva |
|---|---|---|
| Pelo menos quatro microsserviços | web, video, scanner, quota, notification e importer: seis aplicações | [services](../services), Dockerfiles e [Compose](../docker-compose.yml). Slides 5–6 |
| Pelo menos três linguagens, runtimes distintos | PHP no web; Go em video/scanner/importer; C# em quota/notification | PHP, Go e .NET são três runtimes. Python das ferramentas não precisa ser contado para atender ao mínimo |
| Pelo menos três serviços coordenados por eventos | video, quota, scanner e notification; importer também possui fila interna | [contratos](../contracts/README.md). HTTP continua presente em web → APIs e importer → video |
| Diagrama com serviços, bancos, broker e nuvem | Diagrama AWS da seção 2 da documentação técnica | [DOCUMENTACAO-TECNICA.md](DOCUMENTACAO-TECNICA.md). Slide 5; incluir a seta HTTP importer → video |
| Banco por serviço, sem acesso ao banco de outro serviço | accounts/web; video/video; quota/quota; notification/notification; importer/importer | [init.sql](../infra/postgres/init.sql) e `database` em [provision.py](../infra/ministack/provision.py). Cinco bancos/usuários em uma instância RDS; scanner é sem estado |
| Justificar a escolha do broker | SNS faz fan-out; SQS oferece uma fila por grupo consumidor, reentrega e DLQ | Slides 21 e 32. RabbitMQ é implementação alternativa do mesmo contrato, no modo local |
| Contratos em AsyncAPI, JSON Schema ou Protobuf em contracts/ | JSON Schemas do envelope e dos oito tipos de evento | [contracts](../contracts), [events.go](../services/libs/go/contracts/events.go), [Contracts.cs](../services/libs/dotnet/StreamHub.Shared/Contracts.cs). Slide 20 |
| Envelope comum com os seis campos exigidos | messageId, correlationId, type, version, occurredAt, payload | [envelope.schema.json](../contracts/envelope.schema.json), [bus.go](../services/libs/go/messaging/bus.go), [Envelope.cs](../services/libs/dotnet/StreamHub.Shared/Envelope.cs). Schemas documentam contratos; o runtime valida campos por métodos próprios |
| Dockerfile e health check por serviço | Cada aplicação possui Dockerfile e GET /health | [services](../services); scanner usa porta interna 8090. Slides 5 e 32 |
| Sistema inteiro sobe com docker compose up | Compose constrói seis imagens, espera o MiniStack, roda provision e inicia autoscaler; ECS executa as aplicações | [docker-compose.yml](../docker-compose.yml). Inicialização `docker compose up -d --build` validada na revisão de 24/11; não equivale a ensaio em toda máquina limpa |

As consultas SQL feitas pelos **roteiros de diagnóstico** observam os bancos como evidência de teste.
Isso é diferente de uma aplicação usar o banco de outro serviço para implementar sua regra de negócio.

## 3. Nuvem: mínimo de três categorias, com mensageria obrigatória

| Categoria do enunciado | Recurso utilizado | Aplicação e justificativa | Evidência |
|---|---|---|---|
| Mensageria — obrigatória | SNS + SQS | SNS distribui um evento para interessados; cada grupo consome sua fila SQS com DLQ | [provision.py](../infra/ministack/provision.py), [sqs.go](../services/libs/go/messaging/sqs.go), [SqsBus.cs](../services/libs/dotnet/StreamHub.Shared/SqsBus.cs) |
| Banco de dados | RDS PostgreSQL | SQL e transações locais para estado/inbox/outbox, atualização condicional e locks de linha | [postgres.go](../services/libs/go/postgres/postgres.go), [Messaging.cs](../services/libs/dotnet/StreamHub.Shared/Messaging.cs) |
| Armazenamento de objetos | S3 | Buckets staging e videos; reprodução por URL pré-assinada; reduz dependência de volume compartilhado | [storage](../services/libs/go/storage), `messaging` em [provision.py](../infra/ministack/provision.py), que também cria buckets |
| Computação | ECS | Um Service/task definition por aplicação; scanner com múltiplas tarefas | `deploy` em [provision.py](../infra/ministack/provision.py), [scaler.py](../infra/ministack/scaler.py) |
| Cache | Não utilizado | Categoria opcional: não é necessário usar todas | Não reivindicar implementação |
| Segredos/configuração gerenciados | Não utilizado | Variáveis de ambiente não equivalem a Secrets Manager ou Parameter Store | Não contar como quinta categoria |

**Contagem:** quatro categorias. SNS e SQS juntos contam na mesma categoria de mensageria;
várias tarefas ECS não aumentam a quantidade de categorias. DynamoDB não foi adotado.
No modo alternativo RabbitMQ + PostgreSQL + volume local, os contêineres por si só não comprovam
as outras categorias gerenciadas; a defesa usa o modo MiniStack.

## 4. Infraestrutura e reprodução do ambiente

| Exigência | Aplicação | Situação / evidência |
|---|---|---|
| Escolher nuvem pública ou MiniStack; opções valem igualmente | MiniStack local, versão 1.5.43 no Compose | [docker-compose.yml](../docker-compose.yml), [guia MiniStack](../infra/ministack/README.md). Slide 32 |
| Conferir suporte aos serviços no emulador | SDKs S3/SNS/SQS/RDS/ECS e execução de tarefas/banco locais | Integração do caminho feliz validada; registrar as limitações do emulador. Autoescala é controlador próprio |
| API AWS na porta 4566 e AWS_ENDPOINT_URL | Contêineres apontam para http://ministack:4566; ferramentas do host usam localhost:4566 | [Compose](../docker-compose.yml), fábricas Go/C# e [environments.py](../scripts/demo/environments.py) |
| Socket Docker para recursos reais RDS/ECS | MiniStack recebe /var/run/docker.sock | [Compose](../docker-compose.yml); as tasks e PostgreSQL são contêineres reais |
| Buckets, filas, tópicos e bancos criados por script | provision cria infraestrutura; cada aplicação cria seu schema | [provision.py](../infra/ministack/provision.py), arquivos db.go e constantes Schema nos stores C# |
| Toda infraestrutura versionada, recriável pelo README | Compose, provisionador, init SQL e definições RabbitMQ | [README](../README.md), [infra](../infra). Atende ao requisito de scripts; o bônus IaC tem critério adicional |
| Endpoints, credenciais e nomes de filas por ambiente, permitindo troca de destino | Aplicações usam AWS_ENDPOINT_URL, SNS_TOPIC_PREFIX, DATABASE_URL e variáveis de filas | **Parcial:** o provisionador/ferramentas ainda fixam região, prefixos, credenciais locais e endereços host.docker.internal. Não anunciar implantação real como simples troca de endpoint |
| Alerta de orçamento antes do primeiro deploy público | Não se aplica ao ambiente MiniStack local | Se houver migração para nuvem pública, passa a ser obrigatório |
| Destruir recursos públicos depois da apresentação | Não se aplica ao ambiente MiniStack local | Encerrar os contêineres locais com [stop-ministack.ps1](../scripts/stop-ministack.ps1); não confundir parada local com exclusão de infraestrutura na nuvem |

## 5. Requisitos centrais R1–R6

### R1 — Entrega at-least-once com idempotência

- **Aplicação:** video, quota e notification registram o messageId na mesma transação do efeito.
- **Código:** `MarkProcessed` em [postgres.go](../services/libs/go/postgres/postgres.go);
  `HandleMessage` em [saga.go](../services/video/saga.go);
  `TryMarkProcessedAsync` em [Messaging.cs](../services/libs/dotnet/StreamHub.Shared/Messaging.cs)
  e os [stores de quota](../services/quota/PostgresQuotaStore.cs) e
  [notificação](../services/notification/PostgresNotificationStore.cs).
- **Publicação:** outbox e estado são gravados juntos; os relays preservam o envelope/messageId.
  Se houver publicação duplicada, o inbox do consumidor protege o efeito.
- **Confirmação:** RabbitMQ ack ou SQS DeleteMessage depois do handler bem-sucedido.
- **Demonstração:** [F3](../scripts/demo/f3_duplicates.py), cinco republicações de um messageId;
  [F2](../scripts/demo/f2_kill_consumer.py), interrupção no meio do processamento. Slides 23–26 e 34.
- **Ressalva importante:** scanner não tem banco/inbox e pode repetir o scan. Importer não registra
  messageId em inbox: usa status e Idempotency-Key no upload, mas ainda pode repetir downloads
  e disputar escritas terminais. Logo, R1 não deve ser declarado uniforme em todos os consumidores.

### R2 — Controle de concorrência do recurso escasso

- **Recurso:** cota padrão de dez vídeos por usuário.
- **Código:** `ReserveAsync` em [PostgresQuotaStore.cs](../services/quota/PostgresQuotaStore.cs),
  `UPDATE ... SET used = used + 1 WHERE used < quota_limit RETURNING used` dentro da transação.
  A guarda de estado da saga usa `SELECT ... FOR UPDATE`.
- **Demonstração:** [F5](../scripts/demo/f5_concurrency.py), cem uploads simultâneos de um usuário,
  dez reservas, noventa REJECTED_QUOTA e used=10. Slide 17.
- **Conferência:** contar reservas/estados no SQL; cem respostas 202 não significam cem vagas concedidas.

### R3 — API assíncrona

- **Código:** `upload` em [video/api.go](../services/video/api.go) e `create` em
  [importer/api.go](../services/importer/api.go): HTTP 202 com identificador/statusUrl.
- **Consulta posterior:** GET /videos/{id} e GET /imports/{id}; polling em
  [videos.js](../services/web/src/public/js/pages/videos.js) e
  [imports.js](../services/web/src/public/js/pages/imports.js).
- **Demonstração:** caminho feliz e carga; slides 8–10.
- **Evidência recente:** [test-ministack.ps1](../scripts/test-ministack.ps1) passou em 24/11.
  O scan não bloqueia o HTTP, mas armazenamento e registro inicial ainda fazem parte da requisição.

### R4 — Consumidores concorrentes e discussão de ordenação

- **Código:** scanner provisionado com duas tarefas, réplicas consumindo a mesma fila;
  [worker.go](../services/scanner/worker.go), adaptadores de broker e
  [provision.py](../infra/ministack/provision.py).
- **Ordenação:** não se assume ordem global; video centraliza transições e verifica o estado esperado.
  Eventos incompatíveis com o estado atual são descartados; isso não é uma garantia de FIFO.
- **Demonstração:** [F8](../scripts/demo/f8_scale.py), três réplicas dividindo nove scans;
  contar replica IDs e transições IN_REVIEW em video_history. Slides 15 e 33.
- **Ressalva:** existir três tasks não prova distribuição de carga; conferir quais realmente processaram.

### R5 — Dependência instável simulada

- **Código:** decorator `Unstable` em [engines.go](../services/scanner/engine/engines.go),
  configuração em [engine.go](../services/scanner/engine/engine.go).
- **Ambiente:** SCANNER_LATENCY_MS, SCANNER_LATENCY_JITTER_MS, SCANNER_FAIL_RATE e SCANNER_INFECTED_RATE.
- **Ferramenta:** [set_env.py](../scripts/demo/set_env.py) altera a revisão da task definition no MiniStack.
- **Demonstração:** falha 100% no F1, análise interrompida no F2 e timeout no F7. Slides 29–31.
- **Limite:** a engine EICAR reconhece uma assinatura de teste, não todo malware possível.

### R6 — Reconexão sem reinício manual dos serviços

- **Código:** loops em [sqs.go](../services/libs/go/messaging/sqs.go) e
  [SqsBus.cs](../services/libs/dotnet/StreamHub.Shared/SqsBus.cs); prazos de chamadas e outbox.
  No modo alternativo, [rabbitmq.go](../services/libs/go/messaging/rabbitmq.go) e
  [RabbitMqBus.cs](../services/libs/dotnet/StreamHub.Shared/RabbitMqBus.cs).
- **Demonstração:** [F6](../scripts/demo/f6_broker_down.py), eventos pendentes durante 30 s,
  drenagem após a volta e comparação dos IDs/StartedAt das aplicações. Slide 35.
- **Escopo do ensaio:** no MiniStack, o script corta a rede do emulador para as tarefas; mantém
  aplicativos e RDS executando. S3 também fica inacessível para as tarefas, então usa revisão.
- **Ressalva:** parar o MiniStack inteiro remove infraestrutura de execução; a recuperação via
  Compose é outro cenário e não comprova, sozinha, reconexão de processos mantidos vivos.

## 6. Cenários obrigatórios F1–F8

| Cenário | Onde aplicar/provocar | Resultado que deve ser comprovado | Slides e responsável |
|---|---|---|---|
| F1 — Compensação | [f1_compensation.py](../scripts/demo/f1_compensation.py): scanner com falha 100% | SCAN_ERROR, sem IN_REVIEW, staging removido, cota devolvida e dono notificado | 16 — Jhonathan |
| F2 — Consumidor morre | [f2_kill_consumer.py](../scripts/demo/f2_kill_consumer.py): docker kill na réplica que iniciou | Reentrega, outra réplica conclui, uma única transição persistente | 34 — Rafael |
| F3 — Duplicata | [f3_duplicates.py](../scripts/demo/f3_duplicates.py): mesmo messageId cinco vezes | Uma linha no inbox, uma notificação e duplicatas ignoradas | 26 — Vitor |
| F4 — Venenosa | [f4_poison.py](../scripts/demo/f4_poison.py): payload inválido e corpo não JSON | Tentativas limitadas, chegada à DLQ e mensagem válida posterior processada | 27 — Vitor |
| F5 — Corrida | [f5_concurrency.py](../scripts/demo/f5_concurrency.py): cem requisições para dez vagas | Dez reservas, noventa recusas/compensações; nenhuma cota excedida | 17 — Jhonathan |
| F6 — Broker fora | [f6_broker_down.py](../scripts/demo/f6_broker_down.py): indisponibilidade de rede por 30 s | Eventos preservados, outbox drenado e aplicativos sem reinício | 35 — Rafael |
| F7 — Resposta tardia | [f7_late_response.py](../scripts/demo/f7_late_response.py): timeout curto e scanner pausado | SCAN_TIMEOUT, compensação e descarte do resultado após rejeição | 18 — Jhonathan |
| F8 — Escala horizontal | [f8_scale.py](../scripts/demo/f8_scale.py): três réplicas e nove uploads | Trabalho dividido entre as três e nenhum IN_REVIEW duplicado | 33 — Rafael |

No F7, o handler não revalida o deadline: há uma janela antes de o sweeper rejeitar o vídeo.
O roteiro prova o descarte **após a rejeição**, não uma barreira temporal exata.
Em falhas de S3, a exclusão best-effort pode deixar objetos; SQL e S3 não compartilham commit.

Os documentos de explicação estão em [testes](testes). O professor pode escolher qualquer cenário
e pedir uma falha surpresa; todos devem prever o comportamento antes de executar.
Os scripts incluem checagem de sobrevivência em [common.py](../scripts/demo/common.py).
Eles não foram reexecutados na revisão de 24/11; não confundir sua existência com aprovação atual.

**Cuidado com o agregador:** `run_all.py f99` retorna 0 sem executar nenhum cenário, conforme
reproduzido na revisão. Usar seleções válidas ou executar todos sem filtro, conferindo o resumo.

## 7. Bônus: até +1,0, cada item até +0,2, nota final limitada a 10

| Bônus do enunciado | Aplicação atual | O que falta mostrar |
|---|---|---|
| Tracing distribuído com OpenTelemetry | Não implementado; há correlationId nos logs | Trace real atravessando serviços; correlationId não substitui OpenTelemetry |
| IaC com Terraform, Bicep, Pulumi ou CDK | Scripts Compose/Python recriam o ambiente; nenhuma dessas ferramentas está implementada | Não reivindicar o bônus completo apenas por haver provisionador versionado |
| Autoescala de consumidor pela fila | [scaler.py](../infra/ministack/scaler.py), API ECS e [load_test.py](../scripts/demo/load_test.py) | Evidenciar aumento e redução de réplicas conforme backlog; F8 manual não prova esse bônus |
| CQRS/modelo de leitura separado | Não implementado como projeção independente | Separar classes de consultas/escritas não basta para esse bônus |
| Duas versões de um evento convivendo | Campo version existe, eventos atuais usam v1 | Demonstrar produtores/consumidores v1/v2 compatíveis; o campo sozinho não comprova coexistência |

O teste de carga atual envia taxa fixa e seu código de saída não exige aumento/retorno das réplicas.
Para comprovar autoescala, conferir o pico, a redução ao mínimo, os estados das sagas e as filas.
O controlador é próprio, não Application Auto Scaling nativo da AWS.

## 8. Entrega, defesa e checklist final

- [ ] Confirmar tema e registro prévio com o professor, incluindo integrantes/linguagens/provedor.
- [ ] Usar o diagrama atual de serviços, bancos, mensageria e nuvem, com justificativas de escolha.
- [ ] Apontar no código os mecanismos R1–R6 e explicar as exceções de idempotência.
- [ ] Ensaiar todos os cenários F1–F8 e preparar logs/SQL/IDs para a falha escolhida ao vivo.
- [ ] Ensaiar previsão de falha surpresa: queda de quota, notification, scanner, video, web ou emulador.
- [ ] Demonstrar o caminho feliz com vídeo reproduzível, não somente arquivo sintético.
- [ ] Separar os bônus efetivamente demonstrados dos recursos apenas planejados.
- [ ] Defesa/apresentação: **25/11/2026**, conforme o enunciado.
- [ ] Código-fonte em **Git público até 02/12/2026**; confirmar a visibilidade e o conteúdo entregue.

## 9. Validação recente que pode ser citada com precisão

Em 24/11 passaram Go (`go test -race`/`go vet`), seis testes .NET, 28 testes PHP/73 asserções,
PSR-12, configuração dos dois Compose, inicialização MiniStack e integração de upload 202,
idempotência HTTP, scan, publicação, download S3, cota e notificação. Os cinco health checks
publicados responderam ok. Isso não substitui os ensaios específicos de falhas.

Para os detalhes e limitações, consultar [o relatório da revisão](REVISAO-PROJETO-2026-11-24.md).
