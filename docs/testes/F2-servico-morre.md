# F2: serviço morre no meio do processamento

| | |
|---|---|
| **Cenário do enunciado** | `docker kill` no consumidor durante o processamento. Esperado: mensagem reentregue a outra réplica ou após o reinício, efeito aplicado uma única vez |
| **Requisitos envolvidos** | R1 (at-least-once), R4 (consumidores concorrentes) |
| **Roteiro** | [`scripts/demo/f2_kill_consumer.py`](../../scripts/demo/f2_kill_consumer.py) |
| **Duração medida** | ~25 s no MiniStack |

## A ideia

O consumidor só confirma a mensagem (ack no RabbitMQ, `DeleteMessage` no SQS) **depois** de terminar o trabalho.
Se ele morrer no meio, a mensagem não foi confirmada e o broker a entrega de novo. Isso é o "pelo menos uma vez":
o trabalho pode acontecer duas vezes, mas o efeito no sistema precisa acontecer uma só.

## Como a falha é provocada

1. O roteiro zera `SCANNER_INFECTED_RATE` (no modo local o antivírus sorteia vírus) para o resultado esperado ser
   sempre `IN_REVIEW`, e abre `docker logs -f` em todas as réplicas do scanner.
2. Envia um vídeo.
3. Assim que uma réplica registra `msg=scanning` para esse vídeo, ela leva um `docker kill` (a análise demora de
   0,5 a 3,5 s, então a réplica morre no meio).
4. Se a vítima terminar antes do kill, o roteiro tenta de novo com outro vídeo (até 3 tentativas).

## O que acontece no sistema

| Broker | Reentrega |
|---|---|
| SQS (MiniStack) | A mensagem fica invisível enquanto a réplica trabalha (visibilidade de 10 s, renovada durante o scan). Sem renovação e sem `DeleteMessage`, ela reaparece quando a visibilidade expira |
| RabbitMQ (local) | A conexão cai junto com o processo e a mensagem sem ack volta na hora para `Ready` |

Outra réplica pega a mensagem e publica `VideoScanned`. O ECS repõe a tarefa morta (no local, o compose não repõe;
a outra réplica segura a fila).

Se a vítima tivesse chegado a publicar o resultado, o segundo `VideoScanned` seria descartado: a transição
`SCANNING → IN_REVIEW` usa `SELECT ... FOR UPDATE` e confere o estado esperado (`lockVideo` em
[video/saga.go](../../services/video/saga.go)).

| Peça | Onde no código |
|---|---|
| Ack só depois do handler | [sqs.go](../../services/libs/go/messaging/sqs.go), [rabbitmq.go](../../services/libs/go/messaging/rabbitmq.go) |
| Uma mensagem por vez por réplica | prefetch 1 / `MaxNumberOfMessages=1` nos mesmos arquivos |
| Guarda de estado | `onVideoScanned` e `lockVideo` em [video/saga.go](../../services/video/saga.go) |
| Id da réplica no resultado | `ScannerID` em [scanner/worker.go](../../services/scanner/worker.go) |

## Como rodar

```powershell
python scripts/demo/f2_kill_consumer.py           # MiniStack
python scripts/demo/f2_kill_consumer.py --local   # RabbitMQ
```

## O que o roteiro confere

- A réplica que começou o scan está morta.
- O vídeo chegou a `IN_REVIEW` exatamente uma vez.
- Quem concluiu foi outra réplica (o id fica na nota da linha do tempo `video_history`).

## Como conferir no sistema

- `python scripts/demo/monitor.py`: a mensagem fica "em processamento" na `scanner-scan-requested` até a visibilidade
  expirar e depois volta a "prontas".
- Réplicas: `docker ps --filter ancestor=streamhub-ministack/scanner:dev` (uma nova tarefa aparece no lugar da morta).
- Local: http://localhost:15672 > Queues > `scanner.scan-requested`. A mensagem fica em *Unacked* durante o scan e
  volta para *Ready* no instante do kill.
- A linha do tempo com o id da réplica que concluiu é impressa pelo roteiro.

## Como a falha é desfeita

No MiniStack, o ECS sobe outra tarefa sozinho; no local, o roteiro sobe de novo as réplicas do scanner. No
`finally`, a variável do antivírus volta ao padrão. A checagem de sobrevivência espera as réplicas esperadas ficarem
saudáveis e um upload novo completar a saga.

## Para a apresentação

- **Por que o efeito não duplica?** Só o `video` muda o estado do vídeo, e cada transição confere o estado atual.
  Um scan repetido custa CPU, mas não muda nada.
- **Por que a visibilidade é de 10 s?** É o tempo máximo que uma mensagem fica "presa" a uma réplica morta.
  Valores menores fariam scans longos reaparecerem; por isso a réplica viva renova a visibilidade enquanto trabalha.
