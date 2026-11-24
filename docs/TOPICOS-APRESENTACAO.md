# StreamHub: tópicos para montagem dos slides

Revisão: 24/11/2026. Base: [apresentacao.md](apresentacao.md),
[documentação técnica](DOCUMENTACAO-TECNICA.md), [cenários de falha](testes) e código atual.
Este material fornece o conteúdo do deck; o roteiro original continua sendo o apoio de fala.
Mantém a numeração de 39 slides e a divisão entre os quatro integrantes.

## Mensagem central

**Um vídeo só fica público depois de reservar cota, passar pela análise e receber aprovação humana.
O desafio é manter esse fluxo consistente mesmo com duplicatas, concorrência e indisponibilidade.**

Use até três tópicos curtos por slide. Reserve diagramas para arquitetura, saga e outbox/inbox.
Os comandos e caminhos de código podem ficar nas notas do apresentador.

## Abertura — Lucas

| Slide | Título | Tópicos para o slide | Apoio visual |
|---|---|---|---|
| 1 | StreamHub | Plataforma de vídeos com quarentena; Sistemas Distribuídos/FURB; Lucas, Jhonathan, Vitor e Rafael | Tela inicial ou identidade do projeto |
| 2 | O percurso da apresentação | Experiência do usuário e arquitetura; consistência e mensageria; infraestrutura, falhas e escala | Quatro blocos com os nomes dos responsáveis |

## Bloco 01 — Lucas: arquitetura e experiência do usuário

| Slide | Título | Tópicos para o slide | Apoio visual |
|---|---|---|---|
| 3 | Do envio à publicação | Entrada rápida; processamento assíncrono; publicação controlada | Abertura do bloco |
| 4 | O problema | Análise pode demorar ou falhar; revisão depende de uma pessoa; falhas intermediárias exigem compensação | Linha simples: envio → análise → revisão |
| 5 | Arquitetura do StreamHub | Seis microsserviços em PHP, Go e C#; HTTP nas APIs e eventos no processamento; bancos de propriedade de cada serviço | Diagrama atual de DOCUMENTACAO-TECNICA.md, incluindo importer → video por HTTP |
| 6 | Responsabilidades bem delimitadas | video coordena a saga e a revisão; quota protege o recurso escasso; scanner executa o trabalho escalável e notification informa os usuários | Seis caixas com uma responsabilidade cada |
| 7 | Interface PHP com Yii2 | MVC e PSR-12; dependências injetadas e clientes HTTP substituíveis; sessão, CSRF e assets organizados | Tela de meus vídeos; detalhe das camadas controller → serviço → cliente HTTP |
| 8 | R3: API assíncrona | Upload retorna 202 com identificador; status é consultado posteriormente; 202 significa aceitação, não publicação | Exemplo de resposta e estados visíveis no polling |
| 9 | Importação sem atalho | Pedido de importação também é assíncrono; yt-dlp/ffmpeg baixam o conteúdo; POST /videos usa Idempotency-Key e segue o mesmo fluxo | importer → video → mesma saga |
| 10 | Demonstração do caminho feliz | B segue A; A envia e admin aprova; B recebe a notificação e reproduz o vídeo | Aplicação em localhost:18080; usar vídeo real reproduzível |

**Passagem:** “Agora vamos acompanhar as decisões por trás dessas mudanças de estado.”

## Bloco 02 — Jhonathan: saga, cota e compensação

| Slide | Título | Tópicos para o slide | Apoio visual |
|---|---|---|---|
| 11 | Consistência entre serviços | Transações locais; coordenação por eventos; compensação de falhas | Abertura do bloco |
| 12 | Saga orquestrada | video conhece a sequência; cada serviço confirma sua transação local; falhas provocam ações compensatórias | Sequência video ↔ quota e video ↔ scanner |
| 13 | Máquina de estados | PENDING_QUOTA → SCANNING → IN_REVIEW → PUBLISHED; falhas levam à rejeição; video_history registra a trajetória | Diagrama de estados, com caminho feliz e rejeições |
| 14 | Eventos que movem a saga | QuotaRequested/Reserved/Rejected; ScanRequested/VideoScanned; VideoPublished/Rejected | Setas entre serviços, sem repetir detalhes de infraestrutura |
| 15 | Uma única autoridade sobre o vídeo | Somente video altera o estado; lock de linha e estado esperado; resultados repetidos ou incompatíveis são descartados | Exemplo de dois resultados de scan disputando a mesma transição |
| 16 | F1: compensar uma falha | Scan ERROR rejeita o vídeo; remoção da quarentena é best-effort; evento de rejeição libera cota e notifica o dono | Estado/arquivo/cota antes e depois; roteiro f1_compensation.py |
| 17 | R2/F5: cem pedidos, dez vagas | Cota é o recurso escasso; UPDATE condicional atômico no PostgreSQL; esperado: dez reservas e noventa recusas | SQL simplificado e resultado do roteiro f5_concurrency.py |
| 18 | F7: timeout e resposta tardia | Deadline definido ao iniciar o scan; processo periódico expira vídeos; resultado recebido depois da rejeição não reabre o fluxo | Linha do tempo: scan → timeout → compensação → resultado descartado |

**Precisão:** no F5, os cem uploads podem retornar 202. Os dez sucessos referem-se às reservas,
não a dez respostas HTTP bem-sucedidas. No F7, não afirmar que toda resposta após o instante exato do
deadline é recusada: o handler atual confere o estado; o processo de expiração roda a cada dois segundos.

**Passagem:** “Como os eventos atravessam os serviços sem perder a consistência dessas transações?”

## Bloco 03 — Vitor: contratos e mensageria confiável

| Slide | Título | Tópicos para o slide | Apoio visual |
|---|---|---|---|
| 19 | Comunicação assíncrona confiável | Contratos explícitos; persistência de eventos; consumidores idempotentes | Abertura do bloco |
| 20 | Um envelope comum | messageId e correlationId; type, version e occurredAt; payload com validação de campos | Um envelope JSON curto, com seis campos destacados |
| 21 | SNS distribui, SQS entrega | Um tópico por tipo de evento; uma fila por grupo consumidor e sua DLQ; fan-out e réplicas competindo são padrões diferentes | VideoPublished → quota e notification; ScanRequested → uma fila com N scanners |
| 22 | O risco da escrita dupla | Atualizar SQL e publicar são operações distintas; queda entre elas pode deixar estado sem evento; não existe commit único entre PostgreSQL e SNS/SQS | Dois pequenos fluxos de falha |
| 23 | Outbox transacional | Estado e evento são gravados juntos; relay publica posteriormente; indisponibilidade do broker acumula eventos para nova tentativa | Transação SQL → outbox → relay → SNS |
| 24 | R1: inbox e efeitos idempotentes | Inbox e efeito na mesma transação nos consumidores persistentes da saga; confirmação depois do sucesso; guarda de estado complementa a deduplicação | messageId repetido → efeito já aplicado → confirmação sem repetição |
| 25 | Notificações em C# | Seguir usuários e consultar notificações; publicação avisa dono e seguidores; handler/store com escopo de DI por mensagem | Evento → inbox + INSERT das notificações → commit |
| 26 | F3: cinco entregas, um efeito | Republicar o mesmo messageId cinco vezes; uma notificação e um registro no inbox; evidência nos logs e SQL | Resultado de f3_duplicates.py |
| 27 | F4: isolar mensagens venenosas | Payload inválido falha na validação; reentrega limitada e DLQ; mensagem válida posterior segue normalmente | Fila principal → tentativas → DLQ; resultado de f4_poison.py |

**Frase segura:** “A entrega é pelo menos uma vez; protegemos os efeitos persistentes com inbox e guardas.”
Não generalizar inbox para todos os consumidores: scanner é sem estado, e importer usa guarda de status
e idempotência HTTP, com limitações de concorrência descritas na revisão.

**Passagem:** “Também precisamos sobreviver à morte de um consumidor e adaptar a capacidade à fila.”

## Bloco 04 — Rafael: scanner, nuvem e resiliência

| Slide | Título | Tópicos para o slide | Apoio visual |
|---|---|---|---|
| 28 | Executar, recuperar e escalar | Dependência instável; recursos AWS emulados; testes de recuperação | Abertura do bloco |
| 29 | Scanner sem estado | Lê a quarentena e publica o resultado; erro de análise rejeita o vídeo; falha de publicação mantém a mensagem para nova tentativa | ScanRequested → engine → VideoScanned |
| 30 | Strategy e dependências explícitas | Interfaces para broker, storage e antivírus; implementações escolhidas por ambiente; domínio separado das integrações | Storage local/S3, broker RabbitMQ/SNS-SQS, engines random/EICAR/ClamAV |
| 31 | R5: instabilidade controlada | Latência base e jitter; taxa de falha configurável; nova revisão da task definition altera o scanner | Exemplo set_env.py; diferenciar EICAR de antivírus completo |
| 32 | Quatro categorias de nuvem | SNS/SQS: mensageria; RDS: transações; S3: objetos; ECS: execução dos contêineres | Quatro blocos e uma justificativa curta para cada escolha |
| 33 | R4/F8: escala horizontal e autoescala | Duas tarefas iniciais, limite de seis; controlador consulta a fila e ajusta desiredCount; três réplicas dividem a carga no F8 | F8 manual; gráfico/terminal do teste de carga para a automática |
| 34 | F2: consumidor interrompido | Confirmação só após processamento; visibilidade renovada enquanto trabalha; tarefa morta deixa a mensagem disponível para outra réplica | Morte da réplica, reentrega e uma única transição no banco |
| 35 | R6/F6: broker indisponível | Outbox retém eventos; chamadas com prazo e retry; retorno do broker permite retomar sem reiniciar aplicativos | Evento pendente durante a queda e published_at após a recuperação |

**Configuração atual para o slide 33:** consulta a cada 10 s;
`ceil((prontas + em processamento) / 5)`, limitada entre 2 e 6;
redução para 2 após 60 s de fila vazia no Compose padrão.
O controlador é próprio, em Python, e usa a API ECS do MiniStack para iniciar/remover contêineres reais.
Não apresentar como Application Auto Scaling nativo.

**Distinções para a fala:**

- Dockerfile constrói a imagem; task definition configura a execução; task é a instância;
  ECS Service controla a quantidade de tasks. Inicialmente são seis services e sete tasks.
- F8 demonstra escala horizontal manual. O teste de carga demonstra a decisão automática pela fila.
- O teste atual envia taxa fixa (`--rate`), não uma rampa crescente automática.
- F6 isola a rede do MiniStack por 30 s: aplicações e RDS continuam acessíveis. S3 também fica
  indisponível; por isso o roteiro MiniStack faz revisão durante a queda, não upload novo.
- Parar o emulador inteiro é uma falha mais ampla e exige retomar o ambiente por Compose.

## Encerramento — Lucas

| Slide | Título | Tópicos para o slide | Apoio visual |
|---|---|---|---|
| 36 | Requisitos e evidências | R1: deduplicação; R2: cota atômica; R3: 202; R4: réplicas; R5: instabilidade; R6: reconexão | Matriz R1–R6 → mecanismo → roteiro, com ressalva do importer |
| 37 | Limites conhecidos | SQL e S3 não compartilham transação; autenticação interna e sessões exigem evolução; concorrência do importer e fronteira do deadline precisam de reforço | Três grupos: consistência externa, segurança e robustez |
| 38 | Mesmo domínio, outro provedor | Modo local alternativo com RabbitMQ e volumes; Strategy preserva o fluxo; foco da defesa permanece no MiniStack | Comparação curta dos provedores, sem nova demonstração |
| 39 | O que o trabalho demonstra | Decisões de arquitetura observáveis; recuperação e consistência eventual; perguntas e falha escolhida pelo professor | Síntese e convite para a demonstração escolhida |

## Ensaio e ordem das demonstrações

1. Preparar o ambiente com `docker compose up -d --build` e esperar `MiniStack ready`.
2. Abrir a aplicação e `python scripts/demo/monitor.py --cpu`.
3. Demonstrar o caminho feliz com arquivo de vídeo real.
4. Apresentar mecanismos e evidências já coletadas para os cenários; executar ao vivo o escolhido pelo professor.
5. Se houver tempo, executar `python scripts/demo/load_test.py --rate 3 --duration 60`.
6. Manter os oito roteiros prontos; `run_all.py` é ensaio prévio, não precisa ocupar toda a defesa.

Planejamento sugerido: 20–22 min de conteúdo, 3 min de caminho feliz e 3–5 min para a falha selecionada.
Autoescala ao vivo acrescenta aproximadamente 3 min e deve ter espaço reservado ou evidência gravada.
Os tempos dos arquivos de documentação são históricos, não compromisso de duração na máquina da defesa.

## Afirmações que precisam ser evitadas

| Evitar | Usar |
|---|---|
| “Entre serviços só há eventos.” | “A saga usa eventos; web e importer também chamam APIs HTTP.” |
| “Todo consumidor tem inbox.” | “Os consumidores persistentes da saga usam inbox; scanner e importer têm tratamentos distintos.” |
| “O sistema inteiro é exactly-once.” | “Entrega at-least-once com proteção dos efeitos persistentes nas operações descritas.” |
| “Basta mudar credenciais para implantar na AWS.” | “Os adapters usam SDKs AWS; produção ainda exige infraestrutura, rede, IAM, segredos e balanceamento.” |
| “O EICAR garante que nenhum vírus passa.” | “A engine EICAR reconhece uma assinatura de teste; ClamAV é uma implementação opcional que exige serviço externo.” |
| “A API sempre retorna em milissegundos.” | “O scan é assíncrono; o HTTP ainda espera armazenar o arquivo e registrar a entrada.” |
| “O prazo venceu, então qualquer resposta é rejeitada imediatamente.” | “O processo de expiração rejeita o vídeo; a guarda ignora resultados após essa transição.” |
| “DLQ vazia prova que não houve perda.” | “Comprovamos o destino de cada operação pelos IDs, estados, outboxes, filas e resultados.” |

## Checklist do colega que monta o deck

- [ ] Manter títulos e vocabulário consistentes com os estados/eventos do código.
- [ ] Usar o diagrama AWS atualizado, incluindo a chamada HTTP importer → video.
- [ ] Diferenciar HTTP 202, reserva de cota, scan concluído e vídeo publicado.
- [ ] Não incluir números de desempenho sem informar perfil, máquina e medição correspondente.
- [ ] Separar os requisitos obrigatórios dos bônus: autoescala é bônus; F8 é obrigatório.
- [ ] Expor as exceções de idempotência e os limites SQL/S3 sem prometer garantias globais.
- [ ] Guardar comandos, links de código e detalhes de infraestrutura nas notas, sem sobrecarregar os slides.
- [ ] Confirmar quem opera a demo quando o professor escolher uma falha.
