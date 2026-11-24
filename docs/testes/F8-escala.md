# F8: escala horizontal

| | |
|---|---|
| **Cenário do enunciado** | Subir 3 réplicas de um consumidor. Esperado: carga dividida entre as réplicas, sem efeito duplicado |
| **Requisitos envolvidos** | R4 (consumidores concorrentes), bônus de autoescala (ver [teste de carga](teste-de-carga.md)) |
| **Roteiro** | [`scripts/demo/f8_scale.py`](../../scripts/demo/f8_scale.py) |
| **Duração medida** | ~28 s no MiniStack |

## A ideia

O `scanner` não tem estado nem banco: qualquer réplica pode analisar qualquer vídeo. Várias réplicas consomem a
**mesma fila** (padrão *competing consumers*) e o broker entrega cada mensagem a uma só. Para escalar, basta subir
mais réplicas.

## Como a falha é provocada

1. O roteiro zera `SCANNER_INFECTED_RATE` (todos os vídeos devem chegar à revisão) e sobe o scanner para **3 réplicas**:
   - MiniStack: `desiredCount = 3` no service ECS `scanner` (`provision.py scale scanner 3`);
   - Local: `docker compose -f docker-compose.local.yml up --scale scanner=3`.
2. Espera as 3 réplicas ficarem saudáveis e envia **9 vídeos** de uma vez.

## O que acontece no sistema

- Cada réplica pega **uma mensagem por vez** (prefetch 1 no RabbitMQ, `MaxNumberOfMessages=1` no SQS). Com a análise
  levando de 0,5 a 3,5 s, as mensagens se espalham entre as réplicas.
- Cada resultado leva o id da réplica (`ScannerID`), gravado na nota da linha do tempo
  (`sem vírus (<réplica>), aguardando revisão humana`).
- Só o `video` muda o estado do vídeo, e cada transição confere o estado atual. Mesmo que uma mensagem fosse
  entregue a duas réplicas (reentrega), o segundo resultado seria descartado.

| Peça | Onde no código |
|---|---|
| Consumo uma por vez | [sqs.go](../../services/libs/go/messaging/sqs.go), [rabbitmq.go](../../services/libs/go/messaging/rabbitmq.go) |
| Id da réplica no resultado | [scanner/worker.go](../../services/scanner/worker.go) |
| Guarda de estado | `onVideoScanned` / `lockVideo` em [video/saga.go](../../services/video/saga.go) |
| Escala no ECS | `scale` em [provision.py](../../infra/ministack/provision.py) |

**Ordenação:** com várias réplicas, não há ordem garantida entre os scans. Isso não importa aqui: cada mensagem
trata de um vídeo diferente, e a ordem dos eventos de um mesmo vídeo é garantida pela própria saga (o vídeo só pede o
scan depois de reservar a cota).

## Como rodar

```powershell
python scripts/demo/f8_scale.py           # MiniStack
python scripts/demo/f8_scale.py --local   # RabbitMQ
```

## O que o roteiro confere

- Os scans se dividiram entre as 3 réplicas (≥ 3 ids distintos na linha do tempo).
- Os 9 vídeos chegaram a `IN_REVIEW`.
- Nenhum vídeo tem mais de uma transição para `IN_REVIEW` (sem efeito duplicado).
- Imprime a contagem de scans por réplica.

## Como conferir no sistema

```powershell
# Réplicas e fila ao vivo
python scripts/demo/monitor.py

# Scans por réplica
docker exec $(docker ps -q --filter label=ministack=rds) psql -U postgres -d video -c "select substring(note from '\((.*)\)') as replica, count(*) from video_history where status='IN_REVIEW' group by 1"

# Service ECS (opcional, requer AWS CLI)
aws --endpoint-url http://localhost:4566 ecs describe-services --cluster streamhub --services scanner
```

- Local: `docker compose -f docker-compose.local.yml ps scanner`. No RabbitMQ (http://localhost:15672 > Queues >
  `scanner.scan-requested`), a coluna *Consumers* mostra 3.

## Como a falha é desfeita

Os vídeos de teste são reprovados (cota devolvida). No `finally`, o scanner volta a 2 réplicas e o antivírus volta ao
padrão. Depois roda a checagem de sobrevivência.

## Para a apresentação

- **Por que o scanner e não outro serviço?** É o passo lento (2 s ± 1,5 s por análise) e não tem estado: escalar não
  exige coordenação de banco.
- **E a escala automática?** O F8 mostra a escala manual pedida no enunciado. A automática, pelo tamanho da fila, está
  no [teste de carga](teste-de-carga.md).
