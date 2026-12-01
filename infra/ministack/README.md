# AWS local com MiniStack (modo padrão e da defesa)

## Coordenação da escala manual

`provision.py scale scanner N` estabelece um piso de N tarefas por dez minutos. O controlador
automático pode aumentar a quantidade pela fila, mas não reduzi-la abaixo desse piso durante a reserva.
Um novo pedido substitui o piso anterior; por isso a restauração do F8 para duas tarefas libera a redução
normal. O prazo evita manter a reserva indefinidamente se o roteiro for interrompido.

O comando manual e o controlador usam a mesma trava de arquivo no contêiner `autoscaler`, onde os
roteiros executam o provisionador. A espera da escala verifica também a quantidade originalmente
solicitada, e o F8 aguarda três scanners saudáveis antes dos uploads. Essa coordenação é específica do
emulador local, não representa Application Auto Scaling da AWS.

Regressões automatizadas: `infra/ministack/test_scaling.py`, executado em Linux/Docker, cobrem a
expiração/substituição do piso, a exclusão mútua e a espera que não aceita duas tarefas quando pediu três.

Este é o ambiente padrão do `docker-compose.yml` e não requer conta AWS. O modo alternativo com
PostgreSQL/RabbitMQ em contêiner fica em `docker-compose.local.yml`. Requer Docker Desktop
com contêineres Linux; os roteiros de falha e o teste de carga usam Python 3 com `boto3`
(`pip install -r scripts/demo/requirements.txt`). O provisionador Python é uma ferramenta de
infraestrutura; os serviços continuam em PHP, Go e C#.

```powershell
docker compose up --build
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
consulta ao SQS a cada dez segundos e redução para duas após 60 s sem mensagens (`SCANNER_SCALE_IN_SECONDS`).
`pwsh scripts/start-ministack.ps1` faz o mesmo.

Aplicação: http://localhost:18080 (admin/admin). APIs: vídeo 18081, cota 18082, notificações 18083 e
importação 18084. MiniStack: localhost:4566. Essa porta não pode estar ocupada pelo override
`docker-compose.aws.yml` do modo local.

## Operação durante a demonstração

```powershell
# Troca variáveis de um único service (nova revisão da task definition; os demais seguem rodando)
python scripts/demo/set_env.py scanner SCANNER_FAIL_RATE=1
python scripts/demo/set_env.py video SCAN_TIMEOUT_SECONDS=6

# Escala manual de um service sem porta no host
docker compose run --rm --no-deps provision python provision.py scale scanner 3

# Filas (prontas/em processamento), DLQs, réplicas do scanner e CPU ao vivo
python scripts/demo/monitor.py --cpu

# Teste de carga (o controlador de escala sobe e desce o scanner)
python scripts/demo/load_test.py --rate 3 --duration 60
```

Os roteiros F1–F8 ficam em `scripts/demo` e rodam no MiniStack por padrão (tabela no README principal). O scanner troca
de configuração por deploy contínuo do ECS; serviços com porta fixa no host (ex.: `video`) são zerados e recriados,
com interrupção breve da API.

## Mensageria SNS/SQS: tempos

| Parâmetro | Valor | Motivo |
|---|---|---|
| Visibilidade | 10 s, renovada a cada ~3 s durante o processamento | Se a tarefa morrer (F2), a mensagem reaparece em até 10 s |
| Nova tentativa após falha | 3 s (`ChangeMessageVisibility`) | A mensagem venenosa chega à DLQ em segundos (F4), não em minutos |
| Long poll | 2 s | O emulador pode entregar uma mensagem ao long poll aberto por uma tarefa que acabou de ser encerrada; essa mensagem fica presa até a visibilidade expirar |
| Prazo de resposta HTTP (Go) | 15 s no SQS/SNS, 30 s no S3 | Com o broker fora da rede, uma conexão keep-alive morta pendurava a chamada para sempre |

Ao receber SIGTERM, o consumidor devolve a mensagem que estava processando na hora.

## Limites locais

O MiniStack recebe o socket Docker para criar os contêineres do RDS e das tarefas ECS. Não fixe `hostname` no
serviço `ministack`: ele descobre a própria rede (e a das tarefas) pelo hostname do contêiner.

O MiniStack também emula o ECS e o RDS. Ao ser parado, ele remove as tarefas e o PostgreSQL que criou: isso
equivale a derrubar a região inteira. Para recuperar, rode de novo
`docker compose up -d`: o RDS volta do volume persistido, com os dados intactos, e o
`provision` recria as tarefas. Por isso a F6 (broker fora) corta só a rede do emulador.

Para encerrar o ambiente, use o script de parada (só `docker compose down` não garante parar as tarefas ECS e o
PostgreSQL criado pelo RDS):

```powershell
pwsh scripts/stop-ministack.ps1
```

Não use `down -v` se quiser manter os dados. Para recomeçar do zero, depois do script de parada:
`docker compose down -v` e remova o volume `ministack-rds-*-data`.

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
docker compose logs provision autoscaler
docker compose run --rm --no-deps provision python -c "from provision import client; print(client('ecs').describe_services(cluster='streamhub', services=['scanner']))"
```

O teste de integração em `scripts/test-ministack.ps1` valida upload, análise, publicação, download S3, cota e
notificação, envolvendo os adaptadores Go e C#.

Documentação: https://ministack.org/docs/configuration e https://ministack.org/docs/limitations.
