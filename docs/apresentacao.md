# StreamHub: roteiro interno da apresentação

Material da equipe, não vai para a tela. O deck projetado é o
[StreamHub — Apresentação](https://claude.ai/artifact/NRFcVgNo9Z281C85R5NWkT) (39 slides). Aqui ficam quem fala o
quê, a fala de cada slide, as demos e as perguntas prováveis. A numeração segue a do deck.

A defesa roda **só no modo AWS (MiniStack)**. A demonstração do site fica no fim, depois do slide de requisitos.
As perguntas e a escolha do cenário de falha são conduzidas pelo professor.

Tempo estimado: ~25 min de apresentação + ~5 min de demonstração, cerca de 6 a 7 min por integrante.

## Divisão do grupo

| Bloco | Slides | Integrante | Tema | Requisitos | Cenários de falha |
|---|---|---|---|---|---|
| Abertura | 1–2 | **Lucas** | Capa e agenda | | |
| 01 | 3–10 | **Lucas** | Arquitetura, `web` (PHP/Yii2), API assíncrona e importer | R3 | |
| 02 | 11–18 | **Jonathan** | Saga orquestrada no `video`, cota (C#), compensação e concorrência | R2 | F1, F5, F7 |
| 03 | 19–28 | **Vitor** | Mensageria: envelope, SNS/SQS, outbox/inbox e `notification` | R1 | F3, F4 |
| 04 | 29–37 | **Rafael** | Scanner, Strategy, nuvem (MiniStack: S3, RDS, SNS/SQS, ECS), escala e reconexão | R4, R5, R6 | F2, F6, F8 |
| Encerramento | 38–39 | **Lucas** | Requisitos e demonstração ao vivo do caminho feliz | | |

Por que assim:

- Lucas fica com o PHP, que é o dia a dia dele, e abre a apresentação mostrando o sistema pelo ponto de vista do
  usuário. Também cobre o importer, que é um "cliente" do `video` assim como o web, e fecha com a demo do site.
- Vitor fica com notificações e com os padrões de mensageria que fazem a notificação ser confiável (inbox e outbox).
  Assim o tema não é só "o serviço que insere notificação", mas *por que* ela não se perde nem se repete.
- Rafael fica com nuvem, escala e reconexão, o bloco mais técnico e com mais peças (ECS, SQS, autoescala).
- Jonathan fica com a saga e a cota: um tema bem delimitado, com a máquina de estados num arquivo só
  ([saga.go](../services/video/saga.go)) e demos que já estão roteirizadas (F1, F5, F7).
- O professor escolhe o cenário de falha na hora, então **todos precisam saber explicar todos**. O dono do bloco
  garante que o roteiro roda e conduz a demo.

A saga vem antes da mensageria porque a mensageria é mais fácil de entender depois que o público já viu *quais*
eventos circulam.

## Preparação antes da defesa

```powershell
docker compose up --build                          # sobe tudo; pronto quando o provision imprimir "MiniStack ready"
pip install -r scripts\demo\requirements.txt       # boto3, usado pelos roteiros
pwsh scripts/start-monitor.ps1                     # monitor visual em http://127.0.0.1:18085 (deixar aberto)
python scripts\demo\run_all.py                     # ensaio: roda F1–F8 e mostra o resumo [OK]/[FALHOU]
```

- Aplicação em http://localhost:18080 (avaliador `admin` / `admin`).
- Alternativa ao monitor web, no terminal: `python scripts\demo\monitor.py --cpu`.
- Cada roteiro provoca a falha, confere pela API, logs e SQL, desfaz a falha e roda uma checagem de que o sistema
  sobreviveu. Sai com código 1 se algo falhar.
- No `run_all.py`, use só `f1` a `f8` como filtro: um nome inexistente não roda nada e ainda sai com sucesso.
- Para a demo do site, use um arquivo de vídeo real que toque no navegador.
- Detalhes de cada cenário em [docs/testes](testes) e visão geral em
  [DOCUMENTACAO-TECNICA.md](DOCUMENTACAO-TECNICA.md).
- Para encerrar: `pwsh scripts/stop-ministack.ps1` (só `docker compose down` não para as tarefas ECS nem o RDS).

---

# Abertura: Lucas

## Slide 1: capa

**Fala:** apresentar o grupo e a ideia em uma frase: um vídeo enviado não fica público na hora; ele passa por
cota, antivírus e revisão humana antes de ser publicado, e os seguidores do autor são avisados.

## Slide 2: agenda

**Fala:** a ordem é o sistema pelo olhar do usuário, depois a saga (quais eventos circulam), a mensageria que
torna isso confiável, a infraestrutura AWS e a escala. No fim, o sistema funcionando ao vivo.

---

# Bloco 01: Lucas (arquitetura e interface)

## Slide 3: capa do bloco

## Slide 4: o problema

**Fala:** é um fluxo longo, com dependência lenta (antivírus) e humana (revisão). Não dá para resolver numa única
requisição HTTP síncrona: o usuário ficaria esperando e qualquer falha no meio deixaria tudo pela metade.

## Slide 5: arquitetura

**Fala:** 6 serviços em PHP, Go e C#, cada um com seu banco. Nenhum serviço lê o banco de outro.

## Slide 6: quem fala com quem (diagrama)

**Fala:** ler da esquerda para a direita. O usuário só fala com o web, que chama as APIs por HTTP. HTTP aparece
quando alguém precisa da resposta na hora: web → serviços e importer → video (`POST /videos`). Depois que a API
responde 202, a saga anda por eventos no SNS/SQS. O scanner não tem API nem banco: lê o arquivo no S3 e responde
pela fila. Todos os bancos ficam na mesma instância RDS, um banco e um usuário por serviço.

**Evitar:** "entre serviços só há eventos" (o importer chama o video por HTTP).

## Slide 7: por que essa divisão

**Fala:** a moderação mora dentro do `video` porque só muda o status do vídeo; separar criaria um serviço que precisa
do mesmo registro, com consistência distribuída e nenhum ganho. Scanner, cota e notificação são independentes. O
scanner é o gargalo e não tem estado, então escala sem coordenação.

## Slide 8: web (PHP 8.3 + Yii2)

**Fala:** MVC com DI no container do Yii2. O `ServiceGateway` recebe o cliente HTTP por construtor, então nos testes
PHPUnit trocamos por um gateway falso sem subir serviço nenhum. O usuário logado segue nos headers `X-User-Id` /
`X-User-Name`.

**Mostrar:** [ServiceGateway.php](../services/web/src/http/ServiceGateway.php),
[VideoController.php](../services/web/src/controllers/VideoController.php).

## Slide 9: R3, API assíncrona

**Fala:** `POST /videos` grava na quarentena, registra o vídeo e responde **202** com o id. 202 significa
"aceito", não "publicado". A página consulta o status a cada 3 s. O usuário não espera o antivírus; a requisição
só espera salvar o arquivo e registrar a entrada.

**Mostrar:** `upload` em [api.go](../services/video/api.go),
[videos.js](../services/web/src/public/js/pages/videos.js).

## Slide 10: importer

**Fala:** o importer não ganhou atalho: baixa com yt-dlp e faz `POST /videos` como um usuário comum, então passa
pela mesma quarentena, cota, antivírus e revisão. O header `Idempotency-Key: <importId>` (coluna `UNIQUE` no banco do
`video`) evita dois vídeos para a mesma importação quando a mensagem é reentregue.

**Passagem:** "agora o Jonathan mostra o que acontece por trás de cada mudança de status".

---

# Bloco 02: Jonathan (saga e consistência)

## Slide 11: capa do bloco

## Slide 12: saga orquestrada

**Fala:** não dá para usar transação distribuída (2PC): SNS/SQS não participa dela e ela travaria vários serviços.
Saga é uma sequência de transações locais, cada uma publicando o evento que dispara a próxima. Escolhemos
orquestração porque o fluxo tem ordem rígida e compensação: a máquina de estados fica num lugar só,
[saga.go](../services/video/saga.go).

## Slide 13: máquina de estados

**Fala:** linha de cima é o caminho feliz, linha de baixo é onde cada etapa pode parar. A análise vem antes da
revisão: o revisor só recebe vídeos que passaram pelo scanner. A tabela `video_history` guarda a linha do tempo.

**Evitar:** "nenhum vírus passa". A engine `eicar` reconhece a assinatura de teste EICAR; não é um antivírus
completo (o ClamAV é uma implementação opcional).

## Slide 14: eventos da saga (diagrama de sequência)

**Fala:** ler de cima para baixo. À esquerda, em laranja, o estado do vídeo em cada momento. Só o `video` muda o
status; quota e scanner apenas respondem com eventos. Qualquer resposta negativa (QuotaRejected, INFECTED, ERROR,
timeout ou reprovação) leva a `REJECTED`/`REJECTED_QUOTA` e publica `VideoRejected`, que dispara a compensação.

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

**Demo:** `python scripts/demo/f5_concurrency.py`. 100 uploads simultâneos com cota 10. Os 100 podem receber 202 (a
API só aceitou); o que conta é a reserva: exatamente 10 reservas, 90 `REJECTED_QUOTA` e `used=10`. Código:
`ReserveAsync` em [PostgresQuotaStore.cs](../services/quota/PostgresQuotaStore.cs).

## Slide 18: timeout e resposta tardia (F7)

**Fala:** ao entrar em `SCANNING` o vídeo ganha um `scan_deadline`; `ExpireScans` roda a cada 2 s com
`FOR UPDATE SKIP LOCKED` e rejeita o que venceu. Um resultado que chega **depois da rejeição** encontra o vídeo fora
de `SCANNING` e é descartado.

**Demo:** `python scripts/demo/f7_late_response.py`. O roteiro reduz o timeout para 3 s e congela o scanner com
`docker pause`. O vídeo vai para `REJECTED` (`SCAN_TIMEOUT`) com compensação; quando o scanner é descongelado e
responde, o log mostra `late or duplicate scan result discarded` e o vídeo nunca passa por `IN_REVIEW`.

**Evitar:** "qualquer resposta após o prazo é recusada na hora". Quem rejeita é o `ExpireScans`, a cada 2 s; o
handler confere o status, não o horário.

**Passagem:** "mas como esses eventos chegam com segurança?".

---

# Bloco 03: Vitor (mensageria confiável)

## Slide 19: capa do bloco

## Slide 20: envelope comum

**Fala:** toda mensagem tem `messageId` (base da idempotência), `correlationId` (= id do vídeo, segue a saga nos
logs), `type` (define o tópico SNS `streamhub-<Tipo>`), `version`, `occurredAt` e `payload`. Ao decodificar, o
payload passa por `Validate()`; se falhar, vira `ErrInvalidPayload`, a mensagem venenosa do F4.

**Mostrar:** [contracts/README.md](../contracts/README.md), [envelope.schema.json](../contracts/envelope.schema.json).

## Slide 21: topologia SNS/SQS (diagrama)

**Fala:** à esquerda os tópicos SNS, um por evento; no meio as filas SQS, uma por consumidor; à direita quem consome.
Dois padrões na mesma infraestrutura: fan-out (`VideoPublished` e `VideoRejected` vão para `quota` e `notification`)
e consumidores concorrentes (as réplicas do scanner dividem uma fila). Toda fila tem sua `-dlq`. Tudo criado por
script em `ROUTES` de [provision.py](../infra/ministack/provision.py).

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

**Fala:** o relay pode publicar duas vezes (publicou e caiu antes de marcar), então a entrega é at-least-once. Nos
consumidores da saga com banco (`video`, `quota`, `notification`), o handler começa com
`INSERT INTO processed_messages … ON CONFLICT DO NOTHING`, na mesma transação do efeito. Duas camadas: inbox (mesmo
`messageId`) e guarda de estado (evento novo com efeito repetido).

**Frase-chave:** "a entrega é pelo menos uma vez; protegemos os efeitos persistentes com inbox e guarda de estado".

**Evitar:** "todo consumidor tem inbox". O scanner não tem banco (resultado repetido é barrado pela guarda no
`video`); o importer usa guarda de status e a `Idempotency-Key` no `POST /videos`.

## Slide 25: do commit ao efeito (diagrama)

**Fala:** este slide junta os dois anteriores num caminho só. Produtor: estado e evento na mesma transação. Relay,
SNS e SQS levam o evento. Consumidor: inbox e efeito na mesma transação, e só então a mensagem é apagada. A linha de
baixo responde a cada "e se cair aqui?": antes do commit nada foi publicado; com o broker fora o evento espera no
outbox; se o consumidor falhar a mensagem volta em 3 s e na 4ª vez vai para a DLQ; se repetir, o inbox ignora.

## Slide 26: notification (C#)

**Fala:** minimal API para seguir e listar notificações. `VideoPublished` notifica o dono e todos os seguidores
num único `INSERT … SELECT FROM follows`, na mesma transação do inbox: ou todos recebem, ou ninguém.
`VideoRejected` avisa o dono com o motivo traduzido. Camadas: Endpoints, MessageHandler, Store; um escopo de DI por
mensagem.

**Mostrar:** [PostgresNotificationStore.cs](../services/notification/PostgresNotificationStore.cs).

## Slide 27: F3, mensagem duplicada

**Demo:** `python scripts/demo/f3_duplicates.py`. 5 publicações do mesmo `messageId` geram 1 notificação, 1 linha
no inbox e 4 logs `duplicate … ignored`.

## Slide 28: F4, mensagem venenosa

**Fala:** a mensagem só é apagada depois do commit. Em erro, `ChangeMessageVisibility` de 3 s a devolve logo; no 4º
recebimento (`maxReceiveCount`) a fila a manda para `<fila>-dlq`. As outras mensagens seguem normalmente.

**Demo:** `python scripts/demo/f4_poison.py`. Logs `attempt=1..4` e depois a mensagem na DLQ; uma mensagem válida
publicada em seguida é processada.

**Passagem:** "e quando é o serviço que cai, ou a carga aumenta?".

---

# Bloco 04: Rafael (nuvem AWS e escala)

## Slide 29: capa do bloco

## Slide 30: scanner

**Fala:** sem estado e sem banco. Fail-closed: falha na análise vira `ERROR` e o vídeo é rejeitado, nunca aprovado
na dúvida. Se o publish falhar, não confirma e a mensagem é reentregue.

**Mostrar:** [worker.go](../services/scanner/worker.go).

## Slide 31: Strategy

**Fala:** broker, storage e antivírus ficam atrás de interfaces; `NewFromEnv` escolhe a implementação pela variável
de ambiente. Na defesa: SNS + SQS, S3 e o antivírus `eicar` (ClamAV também implementado). Os adapters usam os SDKs
oficiais da AWS.

**Evitar:** "basta trocar endpoint e credenciais para ir para a AWS real". O código dos serviços não muda, mas o
deploy exigiria outro provisionamento (ECR, VPC, IAM, segredos, balanceador).

## Slide 32: R5, dependência instável

**Fala:** o decorator `Unstable` envolve qualquer engine sem mudar o worker. Cada análise leva
`SCANNER_LATENCY_MS ± SCANNER_LATENCY_JITTER_MS` (tempo sorteado) e `SCANNER_FAIL_RATE` simula o antivírus
indisponível. Muda em execução com uma nova revisão da task definition, só do scanner. A instabilidade é simulada,
mas a detecção não: a engine `eicar` lê o arquivo e rejeita como `INFECTED` o que tiver a assinatura de teste EICAR.

**Evitar:** citar `SCANNER_INFECTED_RATE`. Ela só vale para a engine `random` (padrão do modo local); com a
`eicar`, da defesa, não tem efeito. Para mostrar um vídeo infectado, envie um arquivo com a string EICAR.

**Demo:** `python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1`. Código em
[engines.go](../services/scanner/engine/engines.go).

## Slide 33: nuvem com MiniStack

**Fala:** AWS emulada, sem conta e sem custo, com um comando: `docker compose up --build`. O serviço `provision`
cria buckets, tópicos, filas com DLQ, os bancos no RDS e os services no ECS; nada é criado à mão.

## Slide 34: R4, consumidores concorrentes (F8)

**Fala:** cada réplica do scanner pega uma mensagem por vez, e a fila distribui o trabalho. Entre réplicas não há
ordem garantida; a guarda de estado da saga torna isso seguro. O F8 é a escala horizontal **manual** exigida
(`provision.py scale scanner 3`), que reserva um piso de 3 tarefas para o autoscaler não reduzir no meio do teste.

**Demo:** `python scripts/demo/f8_scale.py`: espera três scanners saudáveis, envia 9 uploads, as tarefas dividem os
scans e nenhum vídeo passa duas vezes por `IN_REVIEW`. No fim restaura a configuração anterior.

## Slide 35: autoescala (bônus, diagrama)

**Fala:** o ciclo do diagrama: o [scaler.py](../infra/ministack/scaler.py) lê a fila do scanner a cada 10 s,
calcula `ceil((prontas + em processamento) / 5)` entre 2 e 6 e ajusta o `desiredCount` do service ECS; volta a 2
depois de 60 s com a fila vazia. É um controlador próprio sobre a API do ECS, não o Application Auto Scaling da AWS.

**Demo:** `python scripts/demo/load_test.py --rate 3 --duration 60` com o monitor aberto, mostrando a fila crescer,
as tarefas subirem e depois voltarem a 2. Não citar números de desempenho sem a medição correspondente.

## Slide 36: F2, consumidor morre no meio

**Fala:** a mensagem recebida fica invisível por 10 s e, enquanto o scan roda, a visibilidade é renovada a cada ~3 s
(heartbeat). Com `docker kill`, a renovação para, a mensagem reaparece e outra réplica termina; se as duas
publicarem, a guarda de estado aceita só a primeira.

**Demo:** `python scripts/demo/f2_kill_consumer.py`. Código: `runWithHeartbeat` em
[sqs.go](../services/libs/go/messaging/sqs.go).

## Slide 37: R6 e F6, broker fora do ar

**Fala:** consumidores reconectam em laço, com prazo de resposta nas chamadas AWS para não pendurar. O outbox guarda
os eventos enquanto o broker está fora. O F6 corta só a rede do MiniStack por 30 s, porque parar o emulador derrubaria
ECS e RDS, a "região" inteira. O S3 também fica fora nesse intervalo, por isso o roteiro faz uma revisão, não um
upload novo.

**Demo:** `python scripts/demo/f6_broker_down.py`. Uma revisão feita durante a queda fica no outbox; quando o broker
volta, os serviços reconectam sozinhos, o outbox drena e a cota é devolvida.

**Passagem:** devolver para o Lucas fechar.

---

# Encerramento: Lucas

## Slide 38: requisitos atendidos

**Fala:** recapitular rapidamente; cada linha foi mostrada por alguém do grupo. Separar o obrigatório (F8, escala
manual) do bônus (autoescala).

## Slide 39: demonstração

**Fala:** deixar este slide na tela e trocar para o navegador.

1. Usuário B segue A, em *Usuários*.
2. A envia um vídeo em *Meus vídeos*; o status muda sozinho até `IN_REVIEW`.
3. `admin` aprova em *Revisão*.
4. B recebe a notificação com o link `/stream?id=<id>` e o vídeo toca (Video.js, URL pré-assinada do S3).

Se der tempo, mostrar o monitor (http://127.0.0.1:18085) durante o fluxo. Depois o professor conduz as perguntas e
a escolha do cenário de falha.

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
- **Dá para ir para a AWS real?** O código dos serviços já usa os SDKs da AWS e não muda. O provisionamento atual
  é do MiniStack; na AWS real seriam outro script ou IaC, imagens no ECR, VPC, IAM, segredos e balanceador.
- **Por que a visibilidade é de 10 s?** É o tempo para uma mensagem de um consumidor morto voltar à fila (F2); o
  heartbeat a cada ~3 s impede que um scan longo seja entregue a outra réplica no meio.
- **A autenticação é segura?** Não entre serviços: eles confiam nos headers do web. Em produção seria JWT ou mTLS.

Os pontos abaixo saíram dos slides de propósito. Só falar deles se o professor perguntar:

- **Arquivo no S3 e banco ficam consistentes?** Não há transação que englobe os dois. Na publicação, o arquivo é
  movido antes do commit; se o commit falhar, os dois podem divergir. A exclusão na compensação é best-effort e pode
  deixar um arquivo órfão. A evolução seria uma reconciliação periódica.
- **O importer é idempotente?** A criação do vídeo é (`Idempotency-Key`). O processamento em si não usa inbox:
  duas entregas concorrentes podem baixar o mesmo conteúdo. A evolução seria registrar quem está processando e
  conferir o estado antes de gravar o resultado.
- **E o prazo do scan na fronteira exata?** O handler confere o status, não o `scan_deadline`. Um resultado que
  chega depois do prazo, mas antes do `ExpireScans` rodar (a cada 2 s), ainda é aceito. A evolução seria conferir o
  prazo sob o mesmo lock.
- **Funciona sem nuvem?** Sim, o `docker-compose.local.yml` sobe RabbitMQ, PostgreSQL e storage em volume; a troca
  é só de variáveis de ambiente e os roteiros rodam com `--local`.
