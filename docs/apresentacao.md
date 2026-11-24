# StreamHub: roteiro interno da apresentação

Material da equipe, não vai para a tela. O deck projetado é o
[StreamHub — Apresentação](https://claude.ai/artifact/NRFcVgNo9Z281C85R5NWkT) (39 slides). Aqui ficam quem fala o
quê, a fala de cada slide, as demos e as perguntas prováveis. A numeração segue a do deck.

A defesa roda **só no modo AWS (MiniStack)**. O modo local (RabbitMQ) aparece apenas no slide 38, como menção.

Tempo estimado: ~28 min de apresentação + perguntas, cerca de 7 min por integrante.

## Divisão do grupo

| Bloco | Slides | Integrante | Tema | Requisitos | Cenários de falha |
|---|---|---|---|---|---|
| Abertura | 1–2 | **Lucas** | Capa e agenda | | |
| 01 | 3–10 | **Lucas** | Arquitetura, `web` (PHP/Yii2), API assíncrona e importer | R3 | demo do caminho feliz |
| 02 | 11–18 | **Jhonathan** | Saga orquestrada no `video`, cota (C#), compensação e concorrência | R2 | F1, F5, F7 |
| 03 | 19–27 | **Vitor** | Mensageria: envelope, SNS/SQS, outbox/inbox e `notification` | R1 | F3, F4 |
| 04 | 28–35 | **Rafael** | Scanner, Strategy, nuvem (MiniStack: S3, RDS, SNS/SQS, ECS), escala e reconexão | R4, R5, R6 | F2, F6, F8 |
| Encerramento | 36–39 | **Lucas** | Requisitos, limitações, menção ao modo local e perguntas | | |

Por que assim:

- Lucas fica com o PHP, que é o dia a dia dele, e abre a apresentação mostrando o sistema pelo ponto de vista do
  usuário. Também cobre o importer, que é um "cliente" do `video` assim como o web.
- Vitor fica com notificações e com os padrões de mensageria que fazem a notificação ser confiável (inbox e outbox).
  Assim o tema não é só "o serviço que insere notificação", mas *por que* ela chega exatamente uma vez.
- Rafael fica com nuvem, escala e reconexão, o bloco mais técnico e com mais peças (ECS, SQS, autoescala).
- Jhonathan fica com a saga e a cota: um tema bem delimitado, com a máquina de estados num arquivo só
  ([saga.go](../services/video/saga.go)) e demos que já estão roteirizadas (F1, F5, F7).
- O professor escolhe o cenário de falha na hora, então **todos precisam saber explicar todos**. O dono do bloco
  garante que o roteiro roda e conduz a demo.

A saga vem antes da mensageria porque a mensageria é mais fácil de entender depois que o público já viu *quais*
eventos circulam.

## Preparação antes da defesa

```powershell
docker compose up --build                          # sobe tudo; pronto quando o provision imprimir "MiniStack ready"
pip install -r scripts\demo\requirements.txt       # boto3, usado pelos roteiros
python scripts\demo\monitor.py --cpu               # deixar num segundo terminal: filas, DLQs, réplicas e CPU
python scripts\demo\run_all.py                     # ensaio: roda F1–F8 e mostra o resumo [OK]/[FALHOU]
```

- Aplicação em http://localhost:18080 (avaliador `admin` / `admin`).
- Cada roteiro provoca a falha, confere pela API, logs e SQL, desfaz a falha e roda uma checagem de que o sistema
  sobreviveu. Sai com código 1 se algo falhar.
- Detalhes de cada cenário em [docs/testes](testes) e visão geral em
  [DOCUMENTACAO-TECNICA.md](DOCUMENTACAO-TECNICA.md).
- Para encerrar: `pwsh scripts/stop-ministack.ps1` (só `docker compose down` não para as tarefas ECS nem o RDS).

---

# Abertura: Lucas

## Slide 1: capa

**Fala:** apresentar o grupo e a ideia em uma frase: um vídeo enviado não fica público na hora; ele passa por
cota, antivírus e revisão humana antes de ser publicado, e os seguidores do autor são avisados.

## Slide 2: agenda

**Fala:** a ordem é o sistema pelo olhar do usuário, depois a saga (quais eventos circulam), depois a mensageria que
torna isso confiável e por fim a infraestrutura AWS e a escala.

---

# Bloco 01: Lucas (arquitetura e interface)

## Slide 3: capa do bloco

## Slide 4: o problema

**Fala:** é um fluxo longo, com dependência lenta (antivírus) e humana (revisão). Não dá para resolver numa única
requisição HTTP síncrona: o usuário ficaria esperando e qualquer falha no meio deixaria tudo pela metade.

## Slide 5: arquitetura

**Fala:** 6 serviços em PHP, Go e C#. HTTP só do web para os serviços; entre serviços, somente eventos. Nenhum
serviço lê o banco de outro: a integração é só pelos contratos.

**Mostrar:** diagrama do [README](../README.md).

## Slide 6: por que essa divisão

**Fala:** a moderação mora dentro do `video` porque só muda o status do vídeo; separar criaria um serviço que precisa
do mesmo registro, com consistência distribuída e nenhum ganho. Scanner, cota e notificação são independentes. O
scanner é o gargalo e não tem estado, então escala sem coordenação.

## Slide 7: web (PHP 8.3 + Yii2)

**Fala:** MVC com DI no container do Yii2. O `ServiceGateway` recebe o cliente HTTP por construtor, então nos testes
PHPUnit trocamos por um gateway falso sem subir serviço nenhum. O usuário logado segue nos headers `X-User-Id` /
`X-User-Name`.

**Mostrar:** [ServiceGateway.php](../services/web/src/http/ServiceGateway.php),
[VideoController.php](../services/web/src/controllers/VideoController.php).

## Slide 8: R3, API assíncrona

**Fala:** `POST /videos` grava na quarentena e responde **202** com o id na hora. A página consulta o status a cada
3 s. O usuário não fica preso esperando o antivírus.

**Mostrar:** `upload` em [api.go](../services/video/api.go),
[videos.js](../services/web/src/public/js/pages/videos.js).

## Slide 9: importer

**Fala:** o importer não ganhou atalho: baixa com yt-dlp e faz `POST /videos` como um usuário comum, então passa
pela mesma quarentena, cota, antivírus e revisão. O header `Idempotency-Key: <importId>` (coluna `UNIQUE` no banco do
`video`) evita dois vídeos para a mesma importação quando a mensagem é reentregue.

## Slide 10: demo do caminho feliz

1. Usuário B segue A, em *Usuários*.
2. A envia um vídeo em *Meus vídeos*; o status muda sozinho até `IN_REVIEW`.
3. `admin` aprova em *Revisão*.
4. B recebe a notificação com o link `/stream?id=<id>` e o vídeo toca (Video.js, URL pré-assinada do S3).

**Passagem:** "agora o Jhonathan mostra o que aconteceu por trás de cada mudança de status".

---

# Bloco 02: Jhonathan (saga e consistência)

## Slide 11: capa do bloco

## Slide 12: saga orquestrada

**Fala:** não dá para usar transação distribuída (2PC): SNS/SQS não participa dela e ela travaria vários serviços.
Saga é uma sequência de transações locais, cada uma publicando o evento que dispara a próxima. Escolhemos
orquestração porque o fluxo tem ordem rígida e compensação: a máquina de estados fica num lugar só,
[saga.go](../services/video/saga.go).

## Slide 13: máquina de estados

**Fala:** linha de cima é o caminho feliz, linha de baixo é onde cada etapa pode parar. O antivírus vem antes da
revisão: o revisor nunca abre um arquivo infectado. A tabela `video_history` guarda a linha do tempo.

## Slide 14: eventos da saga

**Fala:** só o `video` muda o status. Quota e scanner apenas respondem com eventos.

## Slide 15: guarda de estado

**Fala:** toda transição faz `SELECT … FOR UPDATE` e confere o estado esperado (`lockVideo`). Exemplo: chegam dois
`VideoScanned` para o mesmo vídeo; o primeiro move para `IN_REVIEW`, o segundo encontra `IN_REVIEW` em vez de
`SCANNING` e é ignorado. Isso cobre duplicadas, atrasadas e fora de ordem.

## Slide 16: compensação (F1)

**Fala:** `reject()` marca `REJECTED` com motivo, apaga o arquivo da quarentena e publica `VideoRejected`; o `quota`
devolve a cota e o `notification` avisa o dono. Apagar o arquivo tem prazo de 10 s e é best-effort, para não segurar
o lock.

**Demo:** `python scripts/demo/f1_compensation.py`. Antivírus com 100% de falha: `REJECTED` (`SCAN_ERROR`) sem
passar por `IN_REVIEW`, arquivo apagado, cota reservada e devolvida, dono notificado.

## Slide 17: R2, concorrência na cota (F5)

**Fala:** `UPDATE quotas SET used = used + 1 WHERE user_id = @u AND used < quota_limit` é uma instrução atômica; o
Postgres trava a linha do usuário e serializa as reservas. Nenhum lock em memória.

**Demo:** `python scripts/demo/f5_concurrency.py`. 100 uploads simultâneos com cota 10: exatamente 10 reservas, 90
`REJECTED_QUOTA` e `used=10`. Código: `ReserveAsync` em
[PostgresQuotaStore.cs](../services/quota/PostgresQuotaStore.cs).

## Slide 18: timeout e resposta tardia (F7)

**Fala:** ao entrar em `SCANNING` o vídeo ganha um `scan_deadline`; `ExpireScans` roda a cada 2 s com
`FOR UPDATE SKIP LOCKED` e rejeita o que venceu.

**Demo:** `python scripts/demo/f7_late_response.py`. O roteiro reduz o timeout para 3 s e congela o scanner com
`docker pause`. O vídeo vai para `REJECTED` (`SCAN_TIMEOUT`) com compensação; quando o scanner é descongelado e
responde, o log mostra `late or duplicate scan result discarded` e o vídeo nunca passa por `IN_REVIEW`.

**Passagem:** "mas como esses eventos chegam com segurança?".

---

# Bloco 03: Vitor (mensageria confiável)

## Slide 19: capa do bloco

## Slide 20: envelope comum

**Fala:** toda mensagem tem `messageId` (base da idempotência), `correlationId` (= id do vídeo, segue a saga nos
logs), `type` (define o tópico SNS `streamhub-<Tipo>`), `version`, `occurredAt` e `payload`. Ao decodificar, o
payload passa por `Validate()`; se falhar, vira `ErrInvalidPayload`, a mensagem venenosa do F4.

**Mostrar:** [contracts/README.md](../contracts/README.md), [envelope.schema.json](../contracts/envelope.schema.json).

## Slide 21: topologia SNS/SQS

**Fala:** um tópico SNS por evento, uma fila SQS por consumidor. Dois padrões na mesma infraestrutura: fan-out
(`VideoPublished` vai para `notification` e `quota`) e consumidores concorrentes (réplicas do scanner dividem uma
fila). Toda fila tem sua `-dlq`. Tudo criado por script em `ROUTES` de
[provision.py](../infra/ministack/provision.py).

## Slide 22: o problema da escrita dupla

**Fala:** exemplo: o `video` muda para `SCANNING`, commita e cai antes de publicar `ScanRequested`; o vídeo fica
preso para sempre. Ou o contrário: publica e a transação falha, e o scanner analisa um vídeo que oficialmente não
mudou de estado. Não existe transação que englobe Postgres e SQS.

## Slide 23: outbox

**Fala:** a regra de negócio nunca chama o broker; grava o evento na tabela `outbox` na mesma transação. Um relay a
cada 500 ms lê as pendentes com `FOR UPDATE SKIP LOCKED`, publica e marca `published_at`. Com o broker fora, os
eventos esperam ali. Exceção: o scanner publica direto porque não tem banco; se falhar, a mensagem volta para a fila.

**Mostrar:** `Enqueue`/`RunOutboxRelay` em [postgres.go](../services/libs/go/postgres/postgres.go) e
[Messaging.cs](../services/libs/dotnet/StreamHub.Shared/Messaging.cs).

## Slide 24: R1, inbox e idempotência

**Fala:** o relay pode publicar duas vezes (publicou e caiu antes de marcar), então a entrega é at-least-once. Todo
consumidor começa com `INSERT INTO processed_messages … ON CONFLICT DO NOTHING`, na mesma transação do efeito.
Duas camadas: inbox (mesmo `messageId`) e guarda de estado (evento novo com efeito repetido).

**Frase-chave:** "não prometemos exactly-once; garantimos at-least-once com efeitos idempotentes".

## Slide 25: notification (C#)

**Fala:** minimal API para seguir e listar notificações. `VideoPublished` notifica o dono e todos os seguidores
num único `INSERT … SELECT FROM follows`, na mesma transação do inbox: ou todos recebem, ou ninguém.
`VideoRejected` avisa o dono com o motivo traduzido. Camadas: Endpoints, MessageHandler, Store; um escopo de DI por
mensagem.

**Mostrar:** [PostgresNotificationStore.cs](../services/notification/PostgresNotificationStore.cs).

## Slide 26: F3, mensagem duplicada

**Demo:** `python scripts/demo/f3_duplicates.py`. 5 publicações do mesmo `messageId` geram 1 notificação, 1 linha
no inbox e 4 logs `duplicate … ignored`.

## Slide 27: F4, mensagem venenosa

**Fala:** a mensagem só é apagada depois do commit. Em erro, `ChangeMessageVisibility` de 3 s a devolve logo; no 4º
recebimento (`maxReceiveCount`) a fila a manda para `<fila>-dlq`. As outras mensagens seguem normalmente.

**Demo:** `python scripts/demo/f4_poison.py`. Logs `attempt=1..4` e depois a mensagem na DLQ; uma mensagem válida
publicada em seguida é processada.

**Passagem:** "e quando é o serviço que cai, ou a carga aumenta?".

---

# Bloco 04: Rafael (nuvem AWS e escala)

## Slide 28: capa do bloco

## Slide 29: scanner

**Fala:** sem estado e sem banco. Fail-closed: falha na análise vira `ERROR` e o vídeo é rejeitado, nunca aprovado
na dúvida. Se o publish falhar, não confirma e a mensagem é reentregue.

**Mostrar:** [worker.go](../services/scanner/worker.go).

## Slide 30: Strategy

**Fala:** broker, storage e antivírus ficam atrás de interfaces; `NewFromEnv` escolhe a implementação pela variável
de ambiente. Na defesa: SNS + SQS, S3 e o antivírus `eicar` (ClamAV também implementado). Para a AWS real, basta
trocar `AWS_ENDPOINT_URL` e as credenciais.

## Slide 31: R5, dependência instável

**Fala:** o decorator `Unstable` envolve qualquer engine sem mudar o worker. Cada análise leva
`SCANNER_LATENCY_MS ± SCANNER_LATENCY_JITTER_MS` (tempo sorteado); `SCANNER_FAIL_RATE` e `SCANNER_INFECTED_RATE`
simulam falhas e vírus. Muda em execução com uma nova revisão da task definition, só do scanner.

**Demo:** `python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1`. Código em
[engines.go](../services/scanner/engine/engines.go).

## Slide 32: nuvem com MiniStack

**Fala:** AWS emulada, sem conta e sem custo, com um comando: `docker compose up --build`. O serviço `provision`
cria buckets, tópicos, filas com DLQ, os bancos no RDS e os services no ECS; nada é criado à mão.

## Slide 33: R4, escala horizontal (F8)

**Fala:** o autoescalador ([scaler.py](../infra/ministack/scaler.py)) lê a fila do scanner a cada 10 s e ajusta o
`desiredCount` entre 2 e 6 (`ceil(mensagens / 5)`), reduzindo depois de um tempo com a fila vazia.

**Demo:** `python scripts/demo/f8_scale.py`: o scanner sobe para 3 tarefas, elas dividem 9 scans e nenhum vídeo passa
duas vezes por `IN_REVIEW`. A autoescala pela fila aparece com `python scripts/demo/load_test.py --rate 3 --duration 60`
e o `monitor.py` aberto.

## Slide 34: F2, consumidor morre no meio

**Fala:** a mensagem recebida fica invisível por 10 s e, enquanto o scan roda, a visibilidade é renovada a cada ~3 s
(heartbeat). Com `docker kill`, a renovação para, a mensagem reaparece e outra réplica termina; se as duas
publicarem, a guarda de estado aceita só a primeira.

**Demo:** `python scripts/demo/f2_kill_consumer.py`. Código: `runWithHeartbeat` em
[sqs.go](../services/libs/go/messaging/sqs.go).

## Slide 35: R6 e F6, broker fora do ar

**Fala:** consumidores reconectam em laço, com prazo de resposta nas chamadas AWS para não pendurar. O outbox guarda
os eventos enquanto o broker está fora. O F6 corta só a rede do MiniStack por 30 s, porque parar o emulador derrubaria
ECS e RDS, a "região" inteira.

**Demo:** `python scripts/demo/f6_broker_down.py`. Uma revisão feita durante a queda fica no outbox; quando o broker
volta, os serviços reconectam sozinhos, o outbox drena e a cota é devolvida.

**Passagem:** devolver para o Lucas fechar.

---

# Encerramento: Lucas

## Slide 36: requisitos atendidos

**Fala:** recapitular rapidamente; cada linha foi mostrada por alguém do grupo.

## Slide 37: limitações conhecidas

**Fala:** mostrar que conhecemos os limites faz parte da defesa. Se perguntarem do S3: na publicação, o arquivo é
movido antes do commit; se o commit falhar depois, o arquivo já está no bucket público com o vídeo ainda em revisão.

## Slide 38: menção honrosa, sem nuvem

**Fala:** uma frase só. O `docker-compose.local.yml` sobe RabbitMQ, PostgreSQL e storage em volume; a troca é só
de variáveis (`BROKER_DRIVER`, `STORAGE_DRIVER`) e os roteiros rodam com `--local`. Serve como prova de que o
Strategy funciona de ponta a ponta.

## Slide 39: perguntas

---

# Perguntas prováveis (todos devem saber)

- **Por que saga e não 2PC?** 2PC trava recursos em vários serviços e depende de um coordenador disponível;
  SNS/SQS não participa de 2PC. Saga troca atomicidade por consistência eventual + compensação.
- **Por que orquestrada?** Fluxo com ordem fixa e compensação; um lugar só para ler a máquina de estados.
- **O que acontece se o `video` cair no meio?** O estado está no banco e o evento no outbox ou na fila; ao
  voltar, ele continua de onde parou. Mensagens não confirmadas voltam para a fila.
- **E se a mesma mensagem chegar duas vezes?** Inbox (mesmo `messageId`) e guarda de estado (evento novo).
- **E fora de ordem?** Só o `video` muda o estado e confere o estado esperado; mensagem fora de hora é descartada.
- **Por que o scanner não usa outbox?** Não tem estado nem banco. Se o publish falhar, ele não confirma a
  mensagem e ela é reentregue, gerando um novo scan.
- **Como a cota não estoura com 100 requisições?** Uma instrução `UPDATE … WHERE used < limit` serializada pelo
  lock de linha do Postgres.
- **Diferença entre SNS e SQS?** SNS distribui (um para muitos); SQS guarda e entrega para quem consome
  (com visibilidade, reentrega e DLQ).
- **Por que um banco por serviço?** Autonomia e baixo acoplamento: um serviço não quebra por mudança de schema
  de outro; a integração é só pelos contratos.
- **Como trocar para a AWS real?** Mudar `AWS_ENDPOINT_URL` e as credenciais; o código não muda.
- **Por que a visibilidade é de 10 s?** É o tempo para uma mensagem de um consumidor morto voltar à fila (F2); o
  heartbeat a cada ~3 s impede que um scan longo seja entregue a outra réplica no meio.
- **A autenticação é segura?** Não entre serviços: eles confiam nos headers do web. Em produção seria JWT ou mTLS.
