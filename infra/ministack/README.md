# AWS local com MiniStack (modo da defesa)

Este ambiente é separado da stack padrão com PostgreSQL/RabbitMQ e não requer conta AWS. Requer Docker Desktop
com contêineres Linux; os roteiros de falha usam PowerShell 7. O provisionador Python é uma ferramenta de
infraestrutura; os serviços continuam em PHP, Go e C#.

```powershell
docker compose -f docker-compose.ministack.yml up --build
```

O único comando constrói as seis imagens (`streamhub-ministack/<serviço>:dev`), inicia o MiniStack e roda o
`provision` (idempotente, a cada `up`), que cria:

- S3: buckets `staging` e `videos`, com persistência dos objetos.
- RDS PostgreSQL: instância `streamhub`, com banco/usuário próprio para cada serviço.
- SNS: tópico `streamhub-<TipoDoEvento>` por evento do contrato.
- SQS: cinco filas, cada uma com DLQ e redrive no quarto recebimento. Nomes lógicos com ponto são convertidos para
  hífen no adaptador (ex.: `quota.events` → `quota-events`). DLQs usam o sufixo `-dlq`.
- ECS: cluster `streamhub`, seis services e duas tarefas iniciais do scanner.

Depois sobe o controlador de escala: scanner entre duas e seis tarefas, alvo de cinco mensagens por tarefa,
consulta ao SQS a cada dez segundos e redução para duas após cinco minutos sem mensagens.
`pwsh scripts/start-ministack.ps1` faz o mesmo (com `-LoadTest`, inclui o painel de carga).

Aplicação: http://localhost:18080 (admin/admin). APIs: vídeo 18081, cota 18082, notificações 18083 e
importação 18084. MiniStack: localhost:4566. Essa porta não pode estar ocupada pelo override antigo
`docker-compose.aws.yml`.

## Operação durante a demonstração

```powershell
# Troca variáveis de um único service (nova revisão da task definition; os demais seguem rodando)
pwsh scripts/ministack/set-env.ps1 scanner SCANNER_FAIL_RATE=1
pwsh scripts/ministack/set-env.ps1 video SCAN_TIMEOUT_SECONDS=6

# Escala manual de um service sem porta no host
docker compose -f docker-compose.ministack.yml run --rm --no-deps provision python provision.py scale scanner 3

# Filas (visíveis/em processamento), incluindo DLQs
docker compose -f docker-compose.ministack.yml run --rm --no-deps provision python tools.py queues
```

Os roteiros F1–F8 ficam em `scripts/ministack` (tabela no README principal). O scanner troca de configuração por
deploy contínuo do ECS; serviços com porta fixa no host (ex.: `video`) são zerados e recriados, com interrupção
breve da API.

## Mensageria SNS/SQS: tempos

| Parâmetro | Valor | Motivo |
|---|---|---|
| Visibilidade | 30 s, renovada a cada 10 s durante o processamento | Se a tarefa morrer (F2), a mensagem reaparece em até 30 s |
| Nova tentativa após falha | 3 s (`ChangeMessageVisibility`) | A mensagem venenosa chega à DLQ em segundos (F4), não em minutos |
| Long poll | 5 s | O emulador pode entregar uma mensagem ao long poll aberto por uma tarefa que acabou de ser encerrada; essa mensagem fica presa até a visibilidade expirar |
| Prazo de resposta HTTP (Go) | 15 s no SQS/SNS, 30 s no S3 | Com o broker fora da rede, uma conexão keep-alive morta pendurava a chamada para sempre |

Ao receber SIGTERM, o consumidor devolve a mensagem que estava processando na hora.

## Limites locais

O MiniStack recebe o socket Docker para criar os contêineres do RDS e das tarefas ECS. Não fixe `hostname` no
serviço `ministack`: ele descobre a própria rede (e a das tarefas) pelo hostname do contêiner.

O MiniStack também emula o ECS e o RDS. Ao ser parado, ele remove as tarefas e o PostgreSQL que criou: isso
equivale a derrubar a região inteira. Para recuperar, rode de novo
`docker compose -f docker-compose.ministack.yml up -d`: o RDS volta do volume persistido, com os dados intactos, e o
`provision` recria as tarefas. Por isso a F6 (broker fora) corta só a rede do emulador.

Para encerrar o ambiente, use o script de parada (só `docker compose down` não garante parar as tarefas ECS e o
PostgreSQL criado pelo RDS):

```powershell
pwsh scripts/stop-ministack.ps1
```

Não use `down -v` se quiser manter os dados. Para recomeçar do zero, depois do script de parada:
`docker compose -f docker-compose.ministack.yml down -v` e remova o volume `ministack-rds-*-data`.

As APIs usam portas fixas e uma réplica neste ambiente. O scanner não publica portas e pode escalar. O web usa
sessão em arquivo; múltiplas réplicas exigiriam sessão compartilhada. Uma implantação real deve usar
balanceamento, descoberta de serviços, task roles e segredos apropriados. As APIs internas continuam confiando
nos headers de usuário, conforme o modo local do projeto.

O controlador de escala é próprio: não simula integralmente Application Auto Scaling/CloudWatch. As métricas SQS
no CloudWatch e os disparos das políticas possuem limitações no MiniStack. Mensagens usam entrega ao menos uma
vez: inbox/outbox e guardas transacionais permanecem essenciais.

Na AWS real, os SDKs podem usar a cadeia padrão de credenciais e endpoints normais, mas este provisionador é
intencionalmente local. A implantação real exige infraestrutura própria.

## Verificação

```powershell
docker compose -f docker-compose.ministack.yml logs provision autoscaler
docker compose -f docker-compose.ministack.yml run --rm --no-deps provision python -c "from provision import client; print(client('ecs').describe_services(cluster='streamhub', services=['scanner']))"
```

O teste de integração em `scripts/test-ministack.ps1` valida upload, análise, publicação, download S3, cota e
notificação, envolvendo os adaptadores Go e C#.

Documentação: https://ministack.org/docs/configuration e https://ministack.org/docs/limitations.
