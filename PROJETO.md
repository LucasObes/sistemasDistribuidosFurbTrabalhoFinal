# Projeto Final: Plataforma de Vídeo com Quarentena e Scan

Trabalho Final de Sistemas Distribuídos (FURB, Prof. Gabriel Castellani de Oliveira).

**Grupo:** Luquinhas, Jonathan, Vitinho e Rafael

> Este documento complementa o PDF `Validacao_Ideia_Trabalho_Final.pdf`. O PDF traz a validação da ideia contra os requisitos (elementos obrigatórios, R1 a R6, F1 a F8, riscos e rascunho do registro). Aqui ficam o resumo do projeto e o que foi discutido depois: divisão do time, tarefas transversais, donos dos cenários, ordem de trabalho e a discussão sobre ECS.

---

## 1. A ideia em resumo

Site de streaming de vídeo. O usuário envia um arquivo ou informa um link do YouTube (o serviço baixa o vídeo). O arquivo vai para o S3, passa por um scan de vírus e só então é publicado. Outros usuários assistem e baixam via link, e podem seguir quem publica.

Fluxo de negócio:

1. Usuário envia o vídeo ou o link e recebe `202` com um `videoId`.
2. O vídeo fica em **quarentena** no S3, sem acesso público.
3. O scanner verifica o arquivo (dependência lenta e instável).
4. **Limpo:** o vídeo é promovido, publicado, e o dono é notificado.
5. **Infectado, erro ou timeout:** a saga compensa (ver seção 2).
6. Ao publicar, um evento único aciona três consumidores: notificação ao dono, fila do avaliador humano (assíncrona) e notificação aos seguidores.

## 2. Decisões de design já tomadas

| Decisão | Motivo |
|---|---|
| **Cota de upload por usuário** (ex.: 10 vídeos) | Cria o recurso escasso exigido por R2 e F5: 100 uploads simultâneos resultam em exatamente 10 aceitos |
| **Saga: reserva cota → quarentena → scan → publica** | Dá uma transação distribuída com compensação real (F1) |
| **Compensação:** liberar cota, apagar objeto do S3, marcar `REJEITADO`, notificar o dono | Passos desfeitos em serviços diferentes |
| **Fail-closed:** erro do scan é tratado como falha, distinto de "infectado" | Ambos compensam, mas por motivos diferentes |
| **Dois buckets:** quarentena e vídeos limpos | O vídeo só é acessível depois de `PUBLICADO` |
| **Resposta tardia (F7):** o scan "limpo" que chega após o timeout é descartado | Não pode ressuscitar um vídeo já rejeitado |
| **Download do YouTube atrás de um adapter** com modo simulado | Evita depender do yt-dlp e dos Termos de Serviço na demo, e permite 100% de falha configurável |
| **Assistir e baixar = presigned URL do S3** | Sem transcodificação nem player sofisticado |
| **Avaliador humano = consumidor assíncrono** que grava item pendente | Endpoint opcional de "reprovar" dispara takedown (extra) |

Nomes usados até agora (rascunho, ainda sem contrato formal):

- **Eventos:** `VideoArmazenado`, `VideoEscaneado`, `VideoPublicado`
- **Estados do vídeo:** `PENDENTE`, `PUBLICADO`, `REJEITADO`, `REJEITADO_COTA`

## 3. Serviços, linguagens e responsáveis

| Serviço | Linguagem | Responsável | Peso |
|---|---|---|---|
| **Video API / orquestrador**: 202 + status, máquina de estados da saga, outbox, presigned URLs, timeout do scan | TypeScript | **Luquinhas** | Alto |
| **Quota**: reserva e liberação atômica (F5) | Go | **Jonathan** | Médio |
| **Scanner**: ClamAV + falhas simuladas, 2+ réplicas | Python | **Vitinho** | Médio |
| **Downloader**: link do YouTube, adapter simulado | Python | **Vitinho** | Baixo |
| **Notification + Social**: seguir, notificar dono, seguidores e avaliador, consumidor idempotente | C# | **Rafael** | Médio |

São 5 serviços em 4 linguagens, acima do mínimo de 4 serviços e 3 linguagens.

O Downloader fica em Python porque o yt-dlp é nativo nessa linguagem, e o Vitinho acumula os dois por serem serviços pequenos.

> **Ajuste pendente:** a divisão foi proposta sem saber a experiência de cada um. Se alguém domina muito uma linguagem, trocar antes de começar.

### Checklist obrigatório por serviço

Cada responsável cuida disto no próprio serviço:

- [ ] Dockerfile
- [ ] Health check
- [ ] Idempotência (R1): `messageId` registrado na mesma transação do efeito
- [ ] Outbox, se o serviço publica eventos
- [ ] Endpoints e credenciais por variável de ambiente
- [ ] Banco próprio (nenhum serviço acessa o banco de outro)
- [ ] DLQ e reconexão automática (R6)

## 4. Trabalho transversal

| Tarefa | Responsável |
|---|---|
| `docker-compose.yml`, script de init do MiniStack (filas, tópicos, buckets, tabelas), README | **Jonathan** |
| Pasta `contracts/` (envelope e schemas dos eventos) | **Rafael** (todos revisam) |
| Estratégia de DLQ, retries e reconexão (R6) | **Jonathan** define, cada um aplica no seu serviço |
| Diagrama de arquitetura e justificativa dos serviços de nuvem | **Luquinhas** |
| Roteiro da apresentação e ensaio dos cenários de falha | Todos |

## 5. Quem opera cada cenário de falha

| Cenário | Dono principal |
|---|---|
| F1 Compensação | Luquinhas |
| F2 Serviço morre no meio | Vitinho (scanner) |
| F3 Mensagem duplicada | Rafael |
| F4 Mensagem venenosa | Rafael |
| F5 Corrida pelo recurso | Jonathan |
| F6 Broker fora do ar | Jonathan e Luquinhas |
| F7 Resposta tardia | Vitinho e Luquinhas |
| F8 Escala horizontal | Vitinho |

O professor escolhe o cenário na hora, então **todos precisam saber explicar qualquer um**. O dono principal garante que o cenário funciona e que o grupo ensaiou.

## 6. Bônus (até +0,2 cada)

- **IaC (Terraform ou CDK):** Jonathan, já que cuida da infra.
- **OpenTelemetry:** Rafael, mas só depois que os serviços básicos estiverem de pé.
- **Autoescala pelo tamanho da fila:** fica natural com ECS, mas só vale se funcionar no ambiente escolhido e for demonstrada.

## 7. Ordem de trabalho

1. **Primeiro:** contratos dos eventos e máquina de estados da saga (Luquinhas e Rafael, juntos). Todos os serviços dependem disso.
2. **Em paralelo:** Jonathan sobe o compose com MiniStack e um exemplo de consumidor idempotente com outbox que os outros possam copiar.
3. **Depois:** cada um implementa o seu serviço contra os contratos.
4. **Por último:** integração, ensaio dos 8 cenários e bônus.

## 8. Discussão: usar ECS ainda é microsserviço?

**Sim**, desde que cada **ECS Service** seja um microsserviço independente. O cluster é só onde os contêineres rodam. O que define microsserviço é a independência de cada serviço.

| Critério | Na prática com ECS |
|---|---|
| Código e deploy próprios | Uma imagem Docker e uma task definition por serviço |
| Banco próprio | Nenhum serviço lê ou escreve no banco de outro |
| Comunicação só por mensageria | Eventos via SNS/SQS, sem chamada direta |
| Escala independente | `desiredCount` separado (scanner com 3 réplicas sem mexer no resto, R4 e F8) |
| Linguagem própria | Cada serviço com seu Dockerfile e health check |

**Não contaria como microsserviço:**

- Uma única task com todos os contêineres juntos (monólito empacotado).
- Todos os serviços compartilhando o mesmo banco ou tabela.
- Serviços que se chamam por HTTP síncrono, sem mensageria.

**Pontos de atenção:**

- ECS entra como categoria de computação. Não é obrigatório (mensageria, S3 e banco já cobrem o mínimo), mas precisa de justificativa se for usado.
- `docker compose up` continua obrigatório. Com ECS no MiniStack, o compose sobe o MiniStack (socket do Docker montado) e um script de init registra cluster, task definitions e services. As imagens precisam estar buildadas antes.
- Confirmar na documentação do MiniStack se o ECS é emulado e como se comporta.
- ECS acrescenta task definitions, networking e IAM, e o foco da nota é o comportamento sob falha.

**Recomendação:**

1. **Base:** `docker compose up` com os 5 serviços e o MiniStack (SNS, SQS, S3, DynamoDB). Isso já satisfaz tudo.
2. **Extra:** migrar para ECS Services só se o MiniStack suportar bem e sobrar tempo (Jonathan cuida do script de init).

## 9. Pendências e próximos passos

- [ ] **Registrar o tema** com o professor o quanto antes (plataforma de vídeo é tema comum). Destacar a cota e a saga de quarentena como diferenciais.
- [ ] Definir o **nome do projeto** (o rascunho do registro ainda tem `[nome]`).
- [ ] Confirmar com cada um a experiência em Go, Python, C# e TypeScript e ajustar a divisão.
- [ ] Verificar no MiniStack: SNS, SQS (incluindo **FIFO**), S3, DynamoDB/RDS e, se for usar, ECS.
- [ ] Decidir a estratégia de **ordenação** (SQS FIFO com `MessageGroupId = videoId` ou guardas de estado na máquina de estados).
- [ ] Escrever o primeiro rascunho de `contracts/` (envelope e eventos).
- [ ] Subir o compose base com MiniStack e um consumidor idempotente de exemplo.

### Prazos

| Entrega | Data |
|---|---|
| Apresentação / defesa | **25/11/2026** |
| Código-fonte no Git público | **02/12/2026** |

Os prazos estão apertados: faltam poucos dias para a apresentação. Priorize um fluxo ponta a ponta mínimo (upload, cota, scan, publicação, notificação) e a compensação (F1) antes de qualquer extra.
