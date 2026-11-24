# Falas da apresentação do StreamHub

Base revisada em 24/11/2026. Texto de ensaio dos 39 slides, agrupado por integrante.
Ordem em palco: Lucas (1–10), Jhonathan (11–18), Vitor (19–27), Rafael (28–35), Lucas (36–39).
As notas “Apoio” e “Transição” orientam a apresentação e não precisam ser lidas literalmente.
Não afirmar que um cenário foi executado sem conferir sua evidência. Demonstre ao vivo a falha
escolhida pelo professor; ensaie os oito antes. O texto não representa novas medições de desempenho.

# Lucas

## Slide 1 — Capa

Bom dia. Nós somos Lucas, Jhonathan, Vitor e Rafael, e vamos apresentar o StreamHub, nosso trabalho de Sistemas Distribuídos.

A proposta é uma plataforma de vídeos com quarentena. Quando alguém envia um vídeo, ele ainda não fica público. Primeiro, o sistema verifica a cota do usuário, executa a análise e aguarda a aprovação de um revisor. Depois da publicação, os seguidores do autor são notificados.

## Slide 2 — Agenda

Vou começar mostrando a aplicação pelo ponto de vista do usuário e explicando a arquitetura. Depois, o Jhonathan apresenta a saga, a cota e as compensações. O Vitor explica como a mensageria mantém os eventos consistentes. Por fim, o Rafael apresenta a infraestrutura, a recuperação de falhas e o escalonamento. No encerramento, retomamos os requisitos e os limites da implementação.

## Slide 3 — Do envio à publicação

Para entender as decisões técnicas, vamos acompanhar o caminho que um vídeo percorre desde o envio até a publicação. A aplicação precisa registrar o pedido rapidamente, continuar o processamento em segundo plano e permitir que o usuário acompanhe o resultado.

## Slide 4 — O problema

Esse fluxo possui etapas com tempos diferentes. A análise pode demorar ou falhar, enquanto a revisão depende de uma pessoa. Não faria sentido manter uma requisição HTTP aberta esperando todas essas etapas.

Também precisamos tratar as falhas intermediárias. Se o sistema reservar uma vaga na cota e a análise falhar, essa vaga precisa ser devolvida. O desafio do trabalho está em manter essa coordenação entre serviços sem depender de uma única transação global.

## Slide 5 — Arquitetura

Dividimos a aplicação em seis microsserviços, usando PHP, Go e C#. O web concentra as páginas e a autenticação. O video recebe os uploads e coordena a saga. O scanner analisa os arquivos, o quota controla as vagas, o notification gerencia seguidores e notificações, e o importer permite importar vídeos do YouTube.

A interface chama as APIs por HTTP. O importer também envia arquivos para o video por HTTP. Já a coordenação da saga acontece por eventos. Cada aplicação é dona do próprio banco; elas compartilham uma instância PostgreSQL, mas não consultam diretamente as tabelas umas das outras.

> Apoio: apontar cada serviço e a seta HTTP importer → video no diagrama AWS atualizado.

## Slide 6 — Por que essa divisão

A divisão acompanha as responsabilidades e necessidades de execução. O scanner é uma etapa lenta e pode executar em várias réplicas. A cota precisa proteger um recurso limitado. As notificações podem ser processadas independentemente, sem bloquear a análise do vídeo.

Já a revisão humana ficou dentro do video porque atua diretamente no estado do vídeo. Criar outro serviço apenas para essa alteração acrescentaria comunicação e coordenação sem um benefício claro para o projeto.

## Slide 7 — Interface PHP com Yii2

Na interface usamos PHP com Yii2, seguindo MVC e PSR-12. Os controllers recebem as requisições, os serviços organizam as chamadas às APIs e as views apresentam os dados. As dependências são injetadas pelo container do Yii2, permitindo substituir as integrações nos testes.

Usamos sessão para autenticação, proteção CSRF nos formulários e arquivos JavaScript e CSS separados por responsabilidade. Uma limitação conhecida é que as APIs internas confiam nos dados de usuário enviados pelo web. Para produção, precisaríamos reforçar essa autenticação entre serviços.

## Slide 8 — R3: API assíncrona

Depois de armazenar o arquivo na quarentena e registrar a operação, a API responde com HTTP 202 e o identificador do vídeo. Esse retorno significa que o pedido foi aceito; ainda não significa que a análise terminou ou que o vídeo foi publicado.

A interface consulta o status a cada três segundos e atualiza a tela. O cliente não espera o scanner dentro da requisição de upload. Entretanto, salvar o arquivo e registrar a entrada ainda fazem parte do tempo dessa requisição.

> Apoio: mostrar a resposta 202 com id/statusUrl e o polling na tela.

## Slide 9 — Importer

Também oferecemos importação pelo link do YouTube. O pedido é registrado e processado em segundo plano. O importer usa yt-dlp e ffmpeg para obter o conteúdo e depois envia o arquivo para a API de vídeo.

Isso mantém um único caminho: o vídeo importado passa pela mesma cota, quarentena, análise e revisão de um upload manual. O identificador da importação é usado como chave de idempotência no upload. Se essa chamada for repetida, a API de vídeo reconhece a criação anterior. Isso protege o upload, mas ainda temos limitações para downloads concorrentes no importer.

## Slide 10 — Demonstração do caminho feliz

Agora vamos mostrar esse fluxo funcionando. Temos dois usuários: B acompanha A. Quando A envia um vídeo, a interface acompanha as mudanças de estado até ele ficar disponível para revisão.

Entrando como avaliador, podemos aprovar o vídeo. Depois da aprovação, ele é publicado e B recebe uma notificação com o link de reprodução. Essa sequência mostra o resultado para o usuário; os próximos blocos explicam como os serviços coordenam cada etapa.

> Apoio: B segue A; A envia vídeo real; aguardar IN_REVIEW; admin aprova; B abre a notificação e reproduz. Aplicação: http://localhost:18080. Não usar o arquivo sintético dos testes para demonstrar reprodução.

> Transição: “Agora que vimos o resultado na aplicação, o Jhonathan vai explicar as decisões e os eventos por trás de cada mudança de estado.”

## Slide 36 — Requisitos e evidências

Retomando os requisitos, usamos seis serviços em três linguagens e quatro categorias AWS emuladas pelo MiniStack. A API é assíncrona, a cota usa atualização atômica, o scanner possui réplicas e a dependência tem falhas configuráveis.

Outbox, inbox e guardas de estado protegem as operações persistentes que descrevemos. Os roteiros F1 a F8 relacionam esses mecanismos às falhas previstas no trabalho. O importer e os efeitos externos possuem ressalvas, então não apresentamos essas garantias como universais para toda a aplicação.

> Apoio: usar a matriz R1–R6; dizer “demonstramos” somente para os cenários efetivamente executados e conferidos pela equipe.

## Slide 37 — Limitações conhecidas

As operações no S3 não participam da transação SQL. Uma falha entre a movimentação do arquivo e o commit pode exigir reconciliação, e a exclusão best-effort pode deixar um objeto órfão.

A autenticação interna e as sessões em arquivo também precisam evoluir para produção ou para múltiplas réplicas do web. Além disso, o importer ainda pode repetir trabalho em entregas concorrentes, e o timeout pode ser reforçado na fronteira exata do prazo. Esses pontos delimitam as garantias atuais e os próximos passos.

## Slide 38 — Modo local alternativo

Além do ambiente MiniStack da defesa, mantivemos um modo com RabbitMQ, PostgreSQL em contêiner e armazenamento em volume. Os recursos externos ficam atrás de interfaces e as implementações são escolhidas por configuração, preservando o fluxo de negócio. Esse modo ajuda no desenvolvimento e na comparação entre provedores, mas a defesa usa o MiniStack para demonstrar as categorias de nuvem.

## Slide 39 — Encerramento

O principal aprendizado foi construir um fluxo que continua fazendo sentido quando as operações demoram, falham ou precisam ser repetidas. Combinamos processamento assíncrono, transações locais, compensação e proteção contra duplicatas.

Os testes permitem observar essas decisões nos estados dos vídeos, nas filas, nos logs e nos bancos. Obrigado. Estamos disponíveis para perguntas e para executar o cenário de falha escolhido.

# Jhonathan

## Slide 11 — Consistência entre serviços

Depois de acompanhar o fluxo pela interface, vamos olhar para a consistência dos dados. Cada serviço confirma suas próprias alterações, mas o resultado depende de várias etapas. Precisamos coordenar essas decisões e desfazer o que for necessário quando alguma etapa falhar.

## Slide 12 — Saga orquestrada

Escolhemos uma saga orquestrada pelo serviço video. Ele conhece a sequência do processo, mantém o estado do vídeo e decide qual evento publicar em cada etapa. A cota e o scanner executam suas responsabilidades e devolvem resultados.

Não existe uma transação única envolvendo PostgreSQL, mensageria e S3 nessa arquitetura. Cada etapa confirma sua transação local. Quando não é possível seguir, executamos compensações. A orquestração deixa a sequência e as decisões de rejeição concentradas em uma máquina de estados que conseguimos inspecionar.

## Slide 13 — Máquina de estados

O vídeo começa em PENDING_QUOTA. Se houver uma vaga, passa para SCANNING. Um resultado limpo permite seguir para IN_REVIEW. A publicação só acontece quando o avaliador aprova.

A cota insuficiente produz REJECTED_QUOTA. Um resultado infectado, um erro de análise, um timeout ou uma reprovação humana podem encerrar o fluxo com rejeição. Cada transição é registrada em video_history, formando a linha do tempo que usamos para investigar e demonstrar o comportamento.

> Apoio: percorrer o caminho feliz e depois apontar as saídas de rejeição no diagrama.

## Slide 14 — Eventos da saga

O video publica QuotaRequested. O quota responde com QuotaReserved ou QuotaRejected. Depois da reserva, o video publica ScanRequested e o scanner devolve VideoScanned.

Ao final, VideoPublished ou VideoRejected informa os interessados. Quota confirma ou libera a reserva, e notification avisa os usuários. Somente o video altera o estado do vídeo. Os outros serviços não escrevem nesse banco; comunicam seus resultados por contratos explícitos.

## Slide 15 — Guarda de estado

Mensagens podem chegar repetidas ou em momentos diferentes do esperado. Por isso, a transição bloqueia a linha do vídeo e verifica seu estado atual.

Se dois resultados tentarem concluir o mesmo scan, o primeiro pode mover SCANNING para IN_REVIEW. O segundo encontra um estado diferente do esperado e é descartado. Essa guarda complementa o inbox: o inbox reconhece o mesmo messageId, enquanto a guarda protege contra um novo evento que tenta repetir uma transição já concluída.

## Slide 16 — F1: compensação

No F1 configuramos a análise para falhar em cem por cento das tentativas. O scanner publica um resultado ERROR e o video rejeita o vídeo com motivo SCAN_ERROR, sem encaminhá-lo para revisão.

A rejeição tenta apagar a quarentena e grava VideoRejected no outbox. O quota devolve a vaga reservada e notification avisa o dono. A exclusão tem prazo e é best-effort: uma falha no S3 não deve impedir que a rejeição e o evento sejam confirmados, embora possa deixar um arquivo para reconciliação posterior.

> Apoio: se F1 for escolhido, executar python scripts/demo/f1_compensation.py e conferir estado, arquivo, cota e notificação.

## Slide 17 — R2/F5: concorrência na cota

O recurso escasso é a cota de dez vídeos por usuário. A reserva usa um UPDATE que incrementa used somente se ele ainda for menor que o limite. O PostgreSQL serializa as atualizações concorrentes daquela linha; não dependemos de um lock em memória de uma réplica.

O F5 envia cem uploads simultâneos para o mesmo usuário. Esperamos dez reservas e noventa recusas por cota. As cem requisições podem retornar HTTP 202, porque esse retorno representa a aceitação do pedido. O resultado da disputa aparece posteriormente nos estados e no banco.

> Apoio: python scripts/demo/f5_concurrency.py; mostrar used=10 e a distribuição 10/90.

## Slide 18 — F7: timeout e resposta tardia

Quando o vídeo entra em SCANNING, recebe um prazo. Um processo periódico procura análises vencidas e rejeita esses vídeos, executando a compensação.

No F7, pausamos o scanner e usamos um timeout curto. Depois da rejeição, liberamos o consumidor. O resultado tardio encontra o vídeo fora de SCANNING e é ignorado. A ressalva é que o handler confere o estado, não o instante exato do deadline: existe uma janela antes de o processo de expiração executar a rejeição.

> Apoio: python scripts/demo/f7_late_response.py; observar SCAN_TIMEOUT, cota devolvida e o log de resultado descartado.

> Transição: “Agora o Vitor vai explicar como esses eventos são persistidos e entregues sem separar a mensagem da mudança de estado.”

# Vitor

## Slide 19 — Mensageria confiável

Já vimos quais eventos movem a saga. Agora precisamos entender como eles chegam aos serviços e o que acontece quando há uma falha entre gravar os dados e publicar uma mensagem. Os principais mecanismos são contratos explícitos, outbox, inbox e confirmação depois do processamento.

## Slide 20 — Envelope comum

Toda mensagem usa o mesmo envelope com seis campos. O messageId identifica a mensagem e permite reconhecer reentregas. O correlationId acompanha a operação; na saga do vídeo, usamos o identificador do vídeo para relacionar os logs.

Também temos type, version, occurredAt e payload. Os JSON Schemas ficam em contracts, e as estruturas das linguagens possuem validação dos campos necessários. O campo version já existe, mas ainda não demonstramos duas versões de um evento convivendo.

> Apoio: mostrar um envelope pequeno, destacando os seis campos, sem expor um arquivo de código inteiro.

## Slide 21 — SNS e SQS

Usamos um tópico SNS por tipo de evento e uma fila SQS para cada grupo consumidor. SNS faz a distribuição; SQS guarda o trabalho até o consumidor conseguir processá-lo.

VideoPublished tem dois interessados: quota e notification recebem suas próprias cópias em filas separadas. No scanner é diferente: várias réplicas disputam as mensagens da mesma fila. Isso distribui trabalho entre réplicas. Cada fila principal também possui sua DLQ para mensagens que falham repetidamente.

## Slide 22 — O problema da escrita dupla

Imagine que o video altere o estado no banco e caia antes de publicar o evento. Os dados dizem que a etapa avançou, mas ninguém recebeu a mensagem para continuar.

O contrário também é problemático: publicar primeiro e depois falhar ao confirmar o banco. O consumidor executaria um trabalho correspondente a uma alteração que não foi confirmada. Como PostgreSQL e SNS/SQS não compartilham uma transação nesse projeto, precisamos de outro mecanismo para ligar a mudança de estado à publicação.

## Slide 23 — Outbox

Na mesma transação que altera o estado, gravamos o envelope do evento na tabela outbox. Depois, um relay lê os eventos pendentes, publica no broker e marca o que foi enviado.

Se o broker estiver fora, o evento continua persistido para nova tentativa. Ainda pode haver duplicação: o relay pode publicar e cair antes de registrar a confirmação. Por isso, outbox resolve a ligação entre estado e intenção de publicar, mas precisa ser combinado com consumidores idempotentes. O scanner publica diretamente porque não possui banco; se a publicação falhar, não confirma a entrada.

## Slide 24 — R1: inbox e idempotência

Nos consumidores persistentes da saga, o primeiro passo é tentar registrar o messageId no inbox, dentro da mesma transação do efeito. Se ele já existe, a entrega é reconhecida sem repetir a alteração. Se o efeito falhar, o registro também é desfeito.

A entrega continua sendo pelo menos uma vez. O que protegemos são os efeitos persistentes dessas operações. Não generalizamos o mecanismo para todos os consumidores: o scanner pode repetir trabalho, e o importer usa status e chave de idempotência HTTP, ainda com limitações de concorrência.

## Slide 25 — Notification em C#

O notification expõe as operações de seguir usuários, consultar notificações e marcar como lidas. Quando recebe VideoPublished, cria a notificação do dono e dos seguidores dentro da mesma transação do inbox.

A implementação separa endpoints HTTP, handler de mensagens e store de persistência. O consumidor cria um escopo de injeção de dependências para cada mensagem. Com isso, a lógica transacional fica concentrada no store e pode ser testada separadamente do transporte.

## Slide 26 — F3: mensagem duplicada

No F3 publicamos o mesmo envelope cinco vezes, preservando o messageId. Queremos observar cinco entregas, mas apenas um efeito persistente.

Conferimos uma única notificação, uma linha correspondente no inbox e os logs das entregas ignoradas. Se o processo tiver confirmado a transação e caído antes de confirmar a mensagem, a reentrega encontrará esse registro. Se ele tiver caído antes do commit, a transação não terá deixado um efeito parcial e a nova tentativa poderá processar normalmente.

> Apoio: python scripts/demo/f3_duplicates.py; evidenciar a mensagem repetida, o inbox e a notificação.

## Slide 27 — F4: mensagem venenosa

Uma mensagem com corpo inválido ou campos obrigatórios ausentes não deve ser repetida indefinidamente. No SQS, a falha reduz o tempo de invisibilidade para permitir uma nova tentativa, e a política da fila encaminha a mensagem para a DLQ depois do limite configurado.

O F4 envia um payload inválido e um corpo que nem é JSON. Depois, envia uma mensagem válida. Precisamos mostrar tanto a chegada das inválidas à DLQ quanto o processamento da válida. A DLQ preserva evidência para investigação; não corrige automaticamente o produtor.

> Apoio: python scripts/demo/f4_poison.py; mostrar tentativas, DLQ e continuidade da fila principal.

> Transição: “O Rafael vai mostrar como esse consumo se comporta quando uma réplica morre, o broker fica indisponível ou a carga aumenta.”

# Rafael

## Slide 28 — Executar, recuperar e escalar

Meu bloco reúne o scanner, a infraestrutura AWS emulada e os cenários de recuperação e escala. A ideia é observar o que acontece com o trabalho pendente quando uma dependência demora, uma tarefa é interrompida ou o sistema recebe mais pedidos do que consegue processar imediatamente.

## Slide 29 — Scanner sem estado

O scanner recebe ScanRequested, lê o arquivo na quarentena e executa a engine de análise. Depois publica VideoScanned com o resultado e o identificador da réplica.

Ele não possui banco. Se a análise falhar, o resultado é ERROR e o vídeo segue para rejeição. Se a publicação falhar, a mensagem de entrada não é confirmada e pode ser entregue novamente. Isso permite repetir o trabalho, enquanto a guarda de estado do video protege a transição persistente. Essa separação também facilita executar várias réplicas do scanner.

## Slide 30 — Strategy

Broker, armazenamento e engine de análise ficam atrás de interfaces, com dependências explícitas. A configuração seleciona as implementações: RabbitMQ ou SNS/SQS; armazenamento local ou S3; engines random, EICAR ou ClamAV.

No ambiente da defesa usamos SNS/SQS, S3 e EICAR. EICAR identifica uma assinatura de teste; não é um antivírus completo. O adapter ClamAV também existe, mas exige um serviço externo. Essa organização facilita trocar integrações sem colocar detalhes do provedor dentro das regras de negócio.

## Slide 31 — R5: dependência instável

O decorator Unstable envolve a engine escolhida e acrescenta a simulação de instabilidade. Podemos configurar latência, variação aleatória dessa latência e taxa de falha por variáveis de ambiente.

No perfil padrão, a latência base é de dois segundos, com jitter de um segundo e meio. A ferramenta set_env altera a configuração do scanner criando uma nova revisão da task definition. Assim conseguimos provocar uma falha controlada e observar seu efeito sem modificar o código da regra de negócio.

> Apoio: python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1; restaurar a configuração após qualquer demonstração manual. Preferir os roteiros completos quando o cenário for escolhido.

## Slide 32 — Nuvem com MiniStack

Usamos quatro categorias AWS emuladas. SNS e SQS fazem mensageria; RDS fornece PostgreSQL; S3 armazena os arquivos; ECS executa os serviços.

Um docker compose up com build constrói as imagens e executa o provisionador. Ele cria os recursos e registra as definições de tarefas. O ECS do MiniStack inicia contêineres reais pelo Docker. Cada Service mantém a quantidade desejada de tasks; o scanner começa com duas. Para produção seriam necessários outros cuidados de rede, IAM, segredos e balanceamento, além das configurações dos SDKs.

> Apoio: diferenciar Dockerfile, imagem, task definition, task e ECS Service. A configuração inicial tem seis services e sete tasks.

## Slide 33 — R4/F8: escala horizontal e automática

O F8 aumenta manualmente o scanner para três réplicas e envia trabalho suficiente para conferir que elas dividem os scans, sem duplicar a transição para revisão.

A autoescala é um mecanismo adicional: nosso controlador consulta a fila a cada dez segundos e calcula a quantidade desejada entre duas e seis tarefas, considerando mensagens prontas e em processamento. No Compose padrão, ele volta ao mínimo após sessenta segundos de fila vazia. É um controlador próprio usando a API ECS, não o Auto Scaling nativo da AWS. O teste de carga permite observar a subida e a redução.

> Apoio: python scripts/demo/f8_scale.py. Para autoescala: python scripts/demo/load_test.py --rate 3 --duration 60 e monitor.py --cpu. O gerador atual tem taxa fixa. Conferir pico e redução; término do script sozinho não comprova o bônus.

## Slide 34 — F2: consumidor morre no meio

Uma mensagem recebida pelo scanner fica temporariamente invisível. Enquanto a análise continua, o consumidor renova essa visibilidade. A confirmação definitiva só acontece após concluir o handler.

No F2, identificamos a réplica que iniciou o scan e executamos docker kill. Ela deixa de renovar a visibilidade e a mensagem pode voltar para outra réplica. Conferimos quem concluiu a análise e se houve uma única transição para IN_REVIEW. O trabalho pode ser repetido; isso não deve produzir duas transições persistentes para o mesmo vídeo.

> Apoio: python scripts/demo/f2_kill_consumer.py; mostrar IDs das réplicas e video_history.

## Slide 35 — R6/F6: broker fora do ar

Os consumidores tentam se reconectar e as chamadas possuem prazos para evitar espera indefinida. Durante a indisponibilidade, os eventos ainda não publicados permanecem no outbox.

No F6 cortamos a comunicação de rede do MiniStack com as tarefas por trinta segundos, mantendo aplicações e banco executando. Como o S3 também fica inacessível para elas, o roteiro faz uma revisão durante a queda. Depois verificamos a drenagem do outbox, a compensação e que os aplicativos não foram reiniciados. Parar o emulador inteiro derrubaria também a infraestrutura que ele gerencia, sendo um cenário diferente.

> Apoio: python scripts/demo/f6_broker_down.py; mostrar pendências no outbox e IDs/StartedAt antes e depois. A recuperação do emulador completo usa docker compose up -d.

> Transição: “Agora devolvo para o Lucas retomar os requisitos e encerrar com as limitações e os aprendizados do trabalho.”
