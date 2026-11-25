# Perguntas e respostas para a defesa do StreamHub

Respostas sugeridas para falar em voz alta, baseadas na implementação atual. Não apresentem emulação local, teste isolado ou mecanismo implementado como garantia de produção. As evidências indicadas podem ser mostradas na demonstração.

## Proposta e arquitetura

### 1. Qual problema o projeto resolve?

**Resposta:** “O StreamHub recebe vídeos e controla o caminho até a publicação. O arquivo fica em quarentena, passa por reserva de cota, análise de vírus e revisão humana. Depois de publicado, o autor e seus seguidores são notificados.”

### 2. O que torna essa aplicação um sistema distribuído?

**Resposta:** “Os serviços executam em processos e contêineres separados, possuem responsabilidades e bancos próprios e se comunicam por HTTP e mensagens. Eles podem falhar e se recuperar em momentos diferentes, sem uma transação única que englobe todos.”

### 3. Quantos serviços vocês possuem e qual a responsabilidade de cada um?

**Resposta:** “Temos seis componentes de aplicação: web, video, scanner, importer, quota e notification. O web apresenta a interface e autentica; video coordena a saga e a revisão; scanner analisa arquivos; importer baixa vídeos do YouTube; quota controla vagas; notification cuida de seguidores e notificações.”

### 4. Por que não fizeram tudo em um monolito?

**Resposta:** “A separação permite demonstrar comunicação assíncrona, isolamento de falhas e escala independente do scanner. Também reconhecemos o custo: há mais componentes, contratos, diagnósticos e estados intermediários para administrar. Para um produto pequeno, um monolito poderia ser mais simples.”

### 5. Por que a moderação não é outro microsserviço?

**Resposta:** “A revisão está diretamente ligada ao estado do vídeo. Mantê-la dentro do serviço video reduz comunicação e complexidade sem prejudicar a demonstração. Se o domínio de moderação crescesse, poderíamos reavaliar essa fronteira.”

### 6. Por que PHP, Go e C#?

**Resposta:** “PHP com Yii2 organiza a aplicação web em MVC. Go foi usado nos serviços de vídeo, análise e importação; C# nos serviços de cota e notificações, com DI e APIs próprias. Os contratos HTTP e de eventos permitem integrar essas linguagens.”

### 7. Mas existem scripts Python. Isso não contradiz as linguagens escolhidas?

**Resposta:** “A aplicação de negócio usa PHP, Go e C#. Python é usado em ferramentas de infraestrutura, monitoramento e testes de falha, não como outro serviço de negócio.”

### 8. Onde está a injeção de dependência?

**Resposta:** “Os serviços recebem suas dependências explicitamente. No Yii2 usamos construtores e o container; em Go, construtores e interfaces pequenas; em C#, o container de DI com stores e handlers separados. Isso permite substituir integrações e testar regras sem acoplá-las diretamente ao provedor.”

### 9. Quais padrões de projeto vocês aplicaram?

**Resposta:** “Strategy e adapters para mensageria, storage e antivírus; saga orquestrada para o fluxo distribuído; inbox e outbox para confiabilidade das mensagens. Também usamos repositórios e stores para separar persistência de endpoints e apresentação.”

## Fluxo, eventos e consistência

### 10. Explique o caminho feliz completo.

**Resposta:** “O upload é recebido e o arquivo vai para staging. O video solicita cota; se ela for reservada, solicita o scan. Sem vírus, o vídeo vai para revisão humana. A aprovação promove o arquivo para o bucket videos e registra o evento de publicação, que confirma a reserva e aciona as notificações.”

**Evidência:** frontend, histórico em `video_history`, registro do vídeo, buckets S3 e notificações.

### 11. Por que o upload responde 202?

**Resposta:** “Porque o pedido foi aceito, mas o processamento ainda não terminou. O 202 não significa que o vídeo passou pela cota, pelo antivírus ou pela revisão. O resultado final é acompanhado pelo estado do vídeo.”

### 12. Por que não aparece 202 no navegador ao importar do YouTube?

**Resposta:** “O navegador envia o formulário ao PHP. O PHP chama o importer e recebe 202, mas responde ao navegador com um redirecionamento 302. Depois o navegador carrega a página e consulta o andamento com respostas 200. São requisições diferentes.”

### 13. O que é a saga e quem a coordena?

**Resposta:** “É uma sequência de etapas locais que, juntas, realizam o fluxo distribuído. O serviço video é o orquestrador: interpreta resultados, decide a próxima etapa e solicita compensações quando necessário. Não existe um commit único envolvendo todos os bancos.”

### 14. Compensação é o mesmo que rollback?

**Resposta:** “Não. Um rollback desfaz uma transação local ainda não confirmada. A compensação é uma nova operação de negócio para corrigir efeitos já confirmados em outros passos, como liberar uma reserva de cota e tentar remover o arquivo em quarentena.”

### 15. Qual é a consistência do sistema?

**Resposta:** “As mudanças dentro de cada banco usam transações locais. Entre serviços, a consistência é eventual: após um evento, cada consumidor atualiza seu estado. Por isso pode existir um intervalo entre a publicação do vídeo e o aparecimento da notificação.”

### 16. Por que misturar HTTP e mensageria?

**Resposta:** “HTTP atende consultas e comandos que precisam de uma resposta imediata de aceitação. Mensagens transportam o trabalho e os resultados entre etapas desacopladas. Não precisamos manter uma requisição HTTP aberta durante todo o processamento do vídeo.”

### 17. Qual a diferença entre SNS e SQS? E onde entra o RabbitMQ?

**Resposta:** “No modo MiniStack, SNS distribui eventos aos interessados, e SQS mantém uma fila para cada consumidor. Por exemplo, VideoPublished interessa a quota e notification. No modo local alternativo, usamos exchange topic e filas RabbitMQ, preservando o envelope e os contratos.”

### 18. Como garantem que o evento não se perde entre o banco e o broker?

**Resposta:** “Gravamos a mudança de estado e o evento no outbox na mesma transação local. Um relay publica os eventos pendentes depois. Se o broker estiver fora, eles continuam no banco e podem ser publicados quando a comunicação voltar.”

### 19. E se o relay publicar e morrer antes de marcar o evento como publicado?

**Resposta:** “O evento pode ser publicado novamente. Por isso não dependemos de entrega única pelo broker: os consumidores persistentes usam inbox, e as transições da saga possuem guardas de estado.”

### 20. Vocês garantem exactly-once?

**Resposta:** “Não afirmamos exactly-once de ponta a ponta. Trabalhamos com possibilidade de reentrega e tornamos efeitos específicos idempotentes usando messageId, inbox transacional e validação do estado esperado. Efeitos externos, como arquivos no S3, exigem cuidados adicionais.”

### 21. Qual a diferença entre messageId e correlationId?

**Resposta:** “messageId identifica um evento específico e permite reconhecer sua reentrega. correlationId relaciona mensagens do mesmo fluxo, normalmente usando o ID do vídeo. Uma saga tem vários eventos diferentes, mas eles podem compartilhar a correlação.”

### 22. O que ocorre se as mensagens chegarem fora de ordem?

**Resposta:** “As transições verificam o estado esperado. Um resultado de scan não pode publicar diretamente um vídeo já rejeitado, por exemplo. Isso evita repetir ou ressuscitar transições; não significa que todo evento fora de ordem será reaplicado depois.”

## Falhas e demonstração

### 23. Como vocês provam resiliência?

**Resposta:** “Os roteiros F1–F8 provocam falhas reais e verificam consequências pelas APIs, bancos, filas e logs. Também realizam uma checagem de sobrevivência com novo upload, saúde dos serviços e drenagem dos eventos pendentes. O monitor ajuda a visualizar, mas a aprovação vem das asserções dos roteiros.”

### 24. O que acontece quando o scanner morre no meio do scan?

**Resposta:** “A mensagem não é confirmada com sucesso. No SQS, ela pode ser entregue novamente após a visibilidade expirar; no RabbitMQ, a mensagem sem confirmação pode voltar à fila. Outra réplica assume, e o serviço video trata eventual duplicação do resultado.”

**Evidência:** F2 e identificação das réplicas no histórico.

### 25. E se o scanner responder depois do timeout?

**Resposta:** “Depois que a saga rejeitou o vídeo por timeout, o resultado tardio é descartado pela guarda de estado. O F7 demonstra que o vídeo continua rejeitado e não volta para revisão. Esse teste não é uma medição precisa do instante limite do timeout.”

### 26. O que acontece quando o broker cai?

**Resposta:** “Os eventos de mudanças locais ficam pendentes no outbox. Quando a conexão volta, os relays retomam a publicação e os consumidores continuam. Isso não significa que toda operação permanece disponível: no F6 do MiniStack, a interrupção também afeta o acesso das tarefas ao S3, e o roteiro demonstra uma revisão durante a queda.”

### 27. O que acontece com uma mensagem inválida?

**Resposta:** “Ela falha no processamento e é reentregue conforme a política da fila. Ao esgotar o limite, vai para a DLQ, isolando o problema. No F4 verificamos também que uma mensagem válida continua sendo processada.”

### 28. Depois de chegar à DLQ, ela volta automaticamente?

**Resposta:** “Não existe consumidor ou fluxo automático de reprocessamento da DLQ no projeto atual. Precisamos investigar a causa e decidir se corrigimos o serviço, reenviamos a mensagem ou a descartamos. Também existe a política de retenção do broker; a DLQ não deve ser tratada como arquivo eterno.”

### 29. Ir para a DLQ devolve a cota automaticamente?

**Resposta:** “Não. DLQ é um mecanismo da mensageria; compensação é uma regra de negócio. A liberação depende da saga e dos eventos de rejeição. Uma mensagem crítica isolada pode exigir intervenção operacional para o fluxo convergir.”

### 30. Como evitam ultrapassar a cota com vários uploads simultâneos?

**Resposta:** “A reserva usa atualização condicional e transação no serviço quota. O limite é verificado no banco, não apenas em um if na aplicação. O F5 envia 100 uploads para um usuário e verifica dez reservas e noventa rejeições, considerando o limite padrão de dez.”

### 31. Por que um upload rejeitado por cota ainda recebeu 202?

**Resposta:** “Porque o pedido de upload foi aceito antes da decisão assíncrona da cota. Depois a saga registra REJECTED_QUOTA e compensa o que for necessário. Aceitação da requisição e aprovação do vídeo são resultados diferentes.”

## ECS e escalabilidade

### 32. Cada Dockerfile é um service ou uma task ECS?

**Resposta:** “O Dockerfile descreve a construção da imagem. A task definition configura como executá-la; cada task é uma instância em execução. O ECS service mantém a quantidade desejada de tasks. O scanner usa a mesma imagem em várias tasks.”

### 33. Quando o scanner escala, sobe outra máquina?

**Resposta:** “No ambiente apresentado, são criadas novas tarefas como contêineres no mesmo Docker local. Não estamos criando novas máquinas EC2. Estamos demonstrando escala horizontal dos consumidores, limitada pelos recursos da máquina hospedeira.”

### 34. Como funciona o autoscaling atual?

**Resposta:** “Um controlador local em Python consulta a fila a cada dez segundos. Considera mensagens prontas e em processamento, com alvo de cinco por tarefa, mínimo de duas e máximo automático de seis. Depois de sessenta segundos de fila vazia, pode reduzir para o mínimo, respeitando reservas manuais temporárias.”

### 35. Então nove mensagens fazem subir a terceira réplica?

**Resposta:** “Não necessariamente. Pela regra atual, arredondar nove dividido por cinco para cima resulta em duas tarefas. Para solicitar três pela carga, o controlador precisa observar pelo menos onze mensagens naquele momento. Um pico rápido também pode desaparecer entre duas consultas.”

### 36. O F8 prova o autoscaling?

**Resposta:** “O F8 prova escala horizontal solicitada manualmente e distribuição dos scans entre réplicas. Para observar autoscaling pela fila, usamos o gerador de carga, os registros do controlador e o número desejado e executando no ECS. São demonstrações diferentes.”

### 37. Por que o F8 falhou durante o desenvolvimento e como corrigiram?

**Resposta:** “O teste solicitava três réplicas, mas o autoscaler podia reduzir para duas antes de a carga começar, pois a fila ainda estava vazia. Coordenamos as atualizações com uma trava e um piso manual temporário. Também passamos a exigir a quantidade solicitada e scanners saudáveis antes da carga.”

**Evidência:** após a correção, o F8 passou com três scans por réplica; outro teste manteve três réplicas por oitenta segundos com fila vazia, sem redução indevida. Ao fim, o ambiente voltou para duas.

### 38. O que acontece se o teste morrer enquanto segura três réplicas?

**Resposta:** “O roteiro tenta restaurar o estado anterior no finally. Se houver encerramento forçado e isso não ocorrer, a reserva manual expira em dez minutos. Depois o controlador volta a decidir conforme a fila e o cooldown.”

## Dados, armazenamento e segurança

### 39. Cada serviço tem seu próprio servidor de banco?

**Resposta:** “Cada serviço persistente possui banco e usuário próprios, mas, na demonstração, compartilham a mesma instância PostgreSQL. É isolamento lógico de dados, não independência física nem alta disponibilidade do banco. O scanner é sem estado e não possui banco.”

### 40. O frontend tem banco?

**Resposta:** “A parte PHP/Yii2 executa no servidor e usa o banco accounts para contas de usuário e autenticação. O navegador não acessa esse banco diretamente. Dados de vídeos, cotas e notificações pertencem aos respectivos serviços e são consultados por APIs.”

### 41. Por que existem repositories no PHP?

**Resposta:** “Para encapsular a persistência que pertence ao web, como as contas. Isso mantém SQL fora dos controllers e views e permite injetar a dependência. Não significa que o PHP acessa diretamente os bancos de todos os outros serviços.”

### 42. Por que separar staging e videos?

**Resposta:** “Staging representa a quarentena. O arquivo aprovado é promovido para videos, removendo a cópia da quarentena. Por isso consultar staging depois da publicação pode retornar vazio, enquanto o objeto existe no bucket videos.”

### 43. A atualização do banco e a movimentação no S3 são uma única transação?

**Resposta:** “Não. A transação PostgreSQL não engloba o S3. Uma falha entre as operações pode deixar inconsistência ou arquivo residual; a exclusão na compensação é best-effort. Uma evolução seria adicionar reconciliação periódica e etapas recuperáveis para esses efeitos externos.”

### 44. Enviar o mesmo vídeo duas vezes gera apenas um registro?

**Resposta:** “Não fazemos deduplicação pelo conteúdo do arquivo. Dois envios independentes podem gerar dois vídeos. A Idempotency-Key evita repetir uma mesma operação quando a mesma chave é reutilizada, como nos retries do envio feito pelo importer.”

### 45. Como a chave é gerada? Ela é separada por usuário?

**Resposta:** “O importer usa o ID da importação, gerado como UUID, na chamada ao serviço video. Atualmente a unicidade da chave é global, não composta com o usuário; isso é uma limitação a corrigir. Também não devemos afirmar que o upload manual pelo PHP já envia uma chave, porque esse fluxo não a envia na implementação atual.”

### 46. Quando um seguidor recebe notificação?

**Resposta:** “Quando o vídeo é aprovado e publicado, não no início do upload ou do download. O serviço notification consome VideoPublished e cria as notificações para o autor e seus seguidores. A exibição depende da atualização da página; não apresentamos isso como push por WebSocket.”

### 47. O antivírus é uma análise completa de malware?

**Resposta:** “No modo MiniStack da demonstração, a engine padrão detecta a assinatura de teste EICAR. Também existem estratégias random e ClamAV. O EICAR comprova o fluxo de detecção e rejeição, mas não equivale a um antivírus completo de produção.”

### 48. Os serviços internos autenticam o usuário com segurança?

**Resposta:** “O web autentica pela sessão PHP. Os serviços internos confiam nos headers X-User-Id e X-User-Name, o que é uma simplificação do ambiente acadêmico. Em produção seria necessário restringir a rede e validar identidade e autorização de forma confiável, sem aceitar esses headers de qualquer cliente.”

### 49. O que precisaria mudar para usar AWS real?

**Resposta:** “Os adapters reduzem o acoplamento dos serviços a provedores, mas migrar não é apenas trocar uma URL. Precisaríamos configurar provisionamento, IAM, rede, secrets, endpoints públicos, observabilidade e políticas de escala e disponibilidade reais. O provisionador e o controlador atuais foram feitos para o ambiente local.”

## Demonstração e avaliação crítica

### 50. Só mostrar o frontend comprova o trabalho?

**Resposta:** “Comprova a experiência do usuário, mas não todas as propriedades distribuídas. Vamos combinar a interface com o estado persistido, histórico da saga, objetos no S3, filas e logs. Os scripts de falha complementam com asserções reproduzíveis.”

### 51. Um health check verde garante que tudo funciona?

**Resposta:** “Não. Ele mostra apenas o que aquele endpoint verifica naquele instante. Um processo saudável pode estar sem consumir mensagens ou depender de outro componente indisponível. Por isso também observamos backlog, outbox, transições e um fluxo funcional de teste.”

### 52. O monitor perde algum acontecimento?

**Resposta:** “Pode perder estados muito rápidos, porque faz consultas por amostragem. Ele mantém uma linha do tempo limitada e coleta um recorte de logs e histórico. Para comprovar cada requisito usamos também os registros persistidos e as asserções do roteiro, sem tratar o painel como tracing completo.”

### 53. Quais são os principais gargalos e pontos únicos de falha?

**Resposta:** “O scanner é um trabalho escalável, mas a revisão humana também limita a publicação. No ambiente local, todos dependem do mesmo host Docker e da mesma instância PostgreSQL; o emulador concentra várias funções. Ter várias réplicas no mesmo computador não oferece a disponibilidade de múltiplas máquinas independentes.”

### 54. Quais melhorias vocês priorizariam?

**Resposta:** “Primeiro, identidade e autorização entre serviços e correção do escopo da Idempotency-Key. Depois, reconciliação entre banco e arquivos, operação de reprocessamento da DLQ e recuperação mais rigorosa de jobs do importer. Para produção, acrescentaríamos métricas persistentes, tracing, gestão de secrets e infraestrutura realmente redundante.”

### 55. Qual é o principal aprendizado do trabalho?

**Resposta:** “Dividir a aplicação em serviços não basta. Precisamos considerar reentrega, concorrência, indisponibilidade, mensagens atrasadas e efeitos externos que não participam da mesma transação. O projeto demonstra esses problemas e os mecanismos usados para manter o fluxo compreensível e recuperável.”

## O que evitar afirmar na defesa

- “202 significa que o vídeo foi importado ou aprovado.” Significa aceitação da solicitação.
- “Não existem mensagens duplicadas.” Elas podem existir; tratamos seus efeitos em pontos específicos.
- “DLQ reprocessa ou compensa sozinha.” Não existe esse fluxo automático atual.
- “O F8 cria outra máquina e prova autoscaling.” Ele solicita réplicas de contêiner e testa distribuição horizontal.
- “EICAR é um antivírus completo.” É uma engine de detecção da assinatura de teste.
- “Cada banco está em um servidor independente.” Na demonstração, compartilham uma instância PostgreSQL.
- “Basta trocar o endpoint para ir para produção.” O provisionamento local e as decisões operacionais precisam ser revistos.
- “Tudo foi testado agora.” Informem qual roteiro foi executado e mostrem seu resultado; implementação e validação são evidências diferentes.

## Ordem curta para ensaiar

1. Proposta e divisão dos serviços: perguntas 1, 3 e 10.
2. Consistência e mensageria: perguntas 13, 15 e 18–22.
3. Resiliência: perguntas 24–30.
4. Escala e falha corrigida: perguntas 32–38.
5. Demonstração e limitações: perguntas 43–55.

Fontes principais: [README](../README.md), [contratos](../contracts/README.md), [arquitetura dos backends](../services/BACKEND.md), [guia do MiniStack](../infra/ministack/README.md), [monitor](MONITOR-APLICACAO.md) e scripts/código citados nesses documentos. Em caso de divergência documental, conferir a implementação antes da apresentação.
