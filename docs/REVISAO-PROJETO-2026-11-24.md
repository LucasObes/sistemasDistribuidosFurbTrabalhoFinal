# Revisão do projeto — 24/11/2026

## Escopo e resultado

Revisão do estado atual do código e de todos os documentos em `docs/`, incluindo o roteiro
`apresentacao.md`, a documentação técnica e os nove documentos de testes/carga.
Referência inicial do repositório: commit `5169866` (`docs e apresentacao`).

A arquitetura está coerente com a proposta de quarentena de vídeos. Evoluíram principalmente a
inicialização do MiniStack por Compose, os mecanismos SQS e os roteiros de demonstração.
Há ressalvas de implementação e de linguagem da apresentação que impedem tratar todas as garantias
como universais. A existência de um roteiro não comprova que ele passou nesta revisão.

O material para o colega montar os slides está em [TOPICOS-APRESENTACAO.md](TOPICOS-APRESENTACAO.md).
O roteiro original foi preservado. Não foram alteradas regras de negócio nesta revisão.

## O que mudou desde a análise anterior

- **Modo padrão:** `docker-compose.yml` passou a provisionar MiniStack/S3/RDS/SNS/SQS/ECS.
  O modo RabbitMQ agora é `docker-compose.local.yml`.
- **Inicialização:** seis serviços `*-image` constroem imagens e terminam. `provision` depende deles
  e do emulador saudável; as aplicações executam como tarefas ECS. O Compose também inicia o autoscaler.
- **Operação ECS:** o provisionador oferece `set` e `scale` para alterar ambiente/réplicas por serviço.
- **SQS:** visibilidade de 10 s no perfil provisionado, heartbeat, atraso de retry de 3 s,
  contagem de recebimentos e chamadas com prazo de resposta. Os relays publicam com prazo de 5 s.
- **Compensação:** exclusão do staging com prazo de 10 s e best-effort, permitindo confirmar
  a rejeição mesmo quando o armazenamento falha.
- **Instabilidade:** latência de 2 s com jitter de 1,5 s no perfil padrão, configurável por ambiente.
- **Demonstração:** scripts F1–F8, abstrações de ambiente MiniStack/local, restauração e verificação
  de sobrevivência; monitor de terminal e teste de carga.
- **Autoescala:** mínimo 2, máximo 6 scanners, consulta a cada 10 s, alvo de 5 mensagens por tarefa;
  o Compose configura redução após 60 s vazios. O fallback de `scaler.py` ainda é 300 s.

## Arquitetura confirmada no código

| Componente | Responsabilidade e integração |
|---|---|
| web — PHP/Yii2 | Contas/sessão, telas, autorização na interface, clientes HTTP injetados; banco accounts |
| video — Go | Upload 202, máquina de estados, revisão e URLs de mídia; banco video |
| scanner — Go | Consome ScanRequested, lê S3 e publica VideoScanned; sem banco; réplicas concorrentes |
| quota — C# | Reserva/confirmação/liberação da cota com transações e atualização condicional; banco quota |
| notification — C# | Seguidores e notificações transacionais; banco notification |
| importer — Go | Baixa conteúdo e faz upload HTTP para video; banco importer |

Há seis serviços e três linguagens de aplicação. Python é usado nas ferramentas de infraestrutura
e demonstração. HTTP também existe entre importer e video; a saga de análise/cota/notificação é
coordenada por eventos. São cinco bancos de propriedade dos respectivos serviços em uma instância
PostgreSQL, não cinco instâncias RDS.

SNS distribui eventos a filas SQS distintas por grupo consumidor. As réplicas do scanner competem
pela mesma fila. S3 separa quarentena de publicação, e o navegador recebe URLs pré-assinadas.
As quatro categorias de nuvem são mensageria, banco, objetos e computação.

## Achados que merecem atenção

### 1. Prioridade alta: R1 não é uniforme no importer

Evidência: [repository.go](../services/importer/repository.go), `StartAttempt`, `Complete` e `Fail`;
[worker.go](../services/importer/worker.go), `Handle`.

O worker não registra `messageId` em inbox. `StartAttempt` permite iniciar novamente uma importação
em DOWNLOADING/UPLOADING porque apenas exclui estados terminais. Duas entregas concorrentes podem
baixar o mesmo conteúdo; depois, as atualizações de conclusão/falha não conferem um proprietário
da execução ou o estado anterior. Um worker atrasado pode sobrescrever o resultado de outro.

`Idempotency-Key` no video protege a criação do vídeo, mas não torna todo o processamento do importer
atômico ou exclusivo. A tabela `processed_messages` existir no banco não significa que esse consumo a utiliza.

**Para os slides:** limitar a afirmação de inbox transacional aos consumidores persistentes da saga
que efetivamente o usam. Scanner sem estado e importer têm estratégias diferentes.
**Evolução:** claim com recuperação após queda, guarda nas escritas terminais e confirmação transacional
do processamento; testar entregas concorrentes e morte antes/depois do upload.

### 2. Prioridade média: F7 demonstra um caso, não uma barreira estrita de deadline

Evidência: [saga.go](../services/video/saga.go), `onVideoScanned` e `ExpireScans`.

O handler confere SCANNING, mas não compara `scan_deadline` antes de aceitar CLEAN.
O processo periódico de expiração roda a cada 2 s. Se o resultado chegar após o prazo e antes de
o sweeper rejeitar a linha, ele ainda poderá mudar o vídeo para IN_REVIEW.

O roteiro atual congela o scanner e o libera depois da rejeição; cobre corretamente a resposta
após a mudança de estado. Não prova o comportamento na fronteira temporal.

**Para os slides:** dizer “resultado recebido após a rejeição por timeout é descartado”.
**Evolução:** verificar o prazo sob o mesmo lock da transição e testar a disputa com o sweeper.

### 3. Prioridade média: SQL e S3 continuam sem commit conjunto

Evidência: [saga.go](../services/video/saga.go), `publish`/`reject`;
[s3.go](../services/libs/go/storage/s3.go), `Move`.

A publicação promove o objeto antes de confirmar SQL. Se o commit falhar, os objetos e o estado
podem divergir. `Move` faz cópia e exclusão, não uma operação conjunta com o PostgreSQL.
A compensação best-effort também pode deixar um objeto órfão se a exclusão falhar.
Além disso, `publish` não cria um prazo específico para `Move`, como `reject` faz para excluir.

**Para os slides:** apresentar como limitação conhecida, sem prometer rollback de arquivos.
**Evolução:** prazo explícito para promoção e reconciliação de efeitos externos.

### 4. Prioridade média: o teste de carga não prova todas as condições de sucesso

Evidência: [load_test.py](../scripts/demo/load_test.py), `follow` e condição final `ok`.

O gerador usa taxa fixa. Considera uma saga encerrada mesmo se o estado terminal for rejeição.
O resultado verde exige ausência de erros HTTP e todas as sagas encerradas; não exige pico de
réplicas acima de 2, retorno efetivo a 2 ou DLQ vazia. A limpeza marca o vídeo como concluído antes
da revisão e ignora exceções dessa revisão.

**Para os slides:** separar “carga terminou”, “resultado de negócio esperado” e “autoescala comprovada”.
Registrar pico, subida/descida, DLQ e estados. Não descrever esse script como rampa automática.
**Evolução:** asserções explícitas para escala, estados aceitáveis e compensação da limpeza.

### 5. Reproduzido: seleção inexistente no agregador de testes retorna sucesso

Comando executado: `python scripts/demo/run_all.py f99`.
Resultado: resumo sem cenários e código de saída **0**.

O agregador filtra os scripts pelo nome, mas não rejeita uma seleção que não corresponde a nenhum.
Isso pode produzir uma evidência verde sem executar teste algum.
**Evolução:** validar os identificadores escolhidos e falhar quando nenhum cenário for selecionado.
Na defesa, usar os identificadores existentes (`f1` a `f8`) ou a execução completa sem filtro.

### 6. Precisão documental: produção e garantias precisam de ressalvas

| Texto atual | Avaliação |
|---|---|
| “HTTP só do web; entre serviços somente eventos” no slide 5 | Há POST HTTP do importer para video; o próprio diagrama técnico já mostra essa seta |
| Inbox em todo consumidor/efeito exatamente uma vez | Generalização indevida: há exceções e efeitos externos fora da transação |
| “Basta trocar endpoint e credenciais para AWS real” | O provisionador recusa endpoints diferentes do MiniStack e fixa conta, credenciais locais, rede e portas; produção exige outro provisionamento e configuração operacional |
| “Antivírus garante que nenhum infectado chega à revisão” | EICAR reconhece assinatura de teste; não é uma garantia de detecção geral de malware |
| Latência HTTP sempre baixa ou “em milissegundos” | O cliente não espera o scan, mas espera salvar o arquivo e registrar a entrada; desempenho depende da carga e do tamanho |
| DLQ vazia equivale a ausência de perda | É um indicador, não prova completa; conferir IDs esperados, estados e eventos persistidos |

O PDF em `output/pdf` é um retrato de 22/11; itens sobre Compose e configuração podem estar
desatualizados. Para a defesa atual, usar código, README e docs revisados.

## Validações executadas nesta revisão

| Verificação | Resultado |
|---|---|
| `docker compose config --quiet` | Aprovado |
| `docker compose -f docker-compose.local.yml config --quiet` | Aprovado |
| Alvo Docker `go-test` | Aprovado nos quatro módulos, com `go test -race` e `go vet`; inclui testes das engines |
| Alvo Docker `dotnet-test` | Aprovado: 6 testes |
| `composer check-style` | Aprovado |
| `composer test` | Aprovado: 28 testes, 73 asserções; contêiner de teste PHP 8.5.13, aplicação configurada para PHP 8.3 |
| `python scripts/check-spacing.py` | Sem pendências |
| Análise sintática dos scripts de infraestrutura/demo | Aprovada: 16 arquivos Python |
| Seleção inexistente em `run_all.py` | Defeito reproduzido, conforme achado 5 |
| `docker compose up -d --build` | Aprovado: provisionamento terminou com `MiniStack ready` |
| `pwsh scripts/test-ministack.ps1` | Aprovado: upload 202, idempotência HTTP, scan, publicação, download S3 de 1 KB, cota e notificação ao seguidor |
| Health checks das cinco APIs publicadas | Aprovados: web :18080, video :18081, quota :18082, notification :18083 e importer :18084 |

O Docker inicialmente estava desligado. Após sua inicialização, foi iniciado o modo padrão para
a conferência operacional, com imagens reconstruídas e tarefas ECS reaplicadas. O ambiente foi
deixado executando ao final. O teste de integração criou dados sintéticos próprios, incluindo um
objeto publicado de 1 KB; não testou a reprodução desse arquivo como vídeo.

O Compose também apontou o contêiner órfão `streamhub-ministack-loadtest-1`, de uma configuração
anterior. Ele não foi removido. A versão atual do repositório documenta monitor e carga em terminal,
e não contém o antigo serviço Go de painel de carga; um contêiner remanescente não comprova que
esse painel faça parte da configuração versionada atual.

Os cenários F1–F8 e o teste de carga **não foram reexecutados nesta revisão**. Os tempos e resultados
nos documentos de testes são evidências históricas declaradas pela equipe, não novas medições desta análise.
Importação real do YouTube e reprodução de vídeo real também não estão cobertas pelos testes unitários.

## Preparação da defesa

1. Concluir o ensaio dos oito cenários no ambiente que será apresentado, guardando logs e saída dos scripts.
2. Revisar os slides de arquitetura, inbox, deadline e AWS real com as ressalvas acima.
3. Mostrar a matriz R1–R6 e diferenciar o obrigatório F8 manual do bônus de autoescala.
4. Usar vídeo reproduzível no caminho feliz; os arquivos sintéticos dos testes não provam reprodução.
5. Garantir uma evidência de subida/descida da escala, sem prometer p95 específico sem medição.
6. Manter os comandos de recuperação e a explicação de falha surpresa à mão.
