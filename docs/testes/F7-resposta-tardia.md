# F7: resposta tardia (timeout da saga)

| | |
|---|---|
| **Cenário do enunciado** | Latência da dependência maior que o tempo de expiração. Esperado: compensação correta do resultado que chegou atrasado |
| **Requisitos envolvidos** | Transação com compensação, R4 (ordenação), R5 (dependência lenta) |
| **Roteiro** | [`scripts/demo/f7_late_response.py`](../../scripts/demo/f7_late_response.py) |
| **Duração medida** | ~29 s no MiniStack |

## A ideia

A saga não pode esperar para sempre por uma dependência lenta. Cada vídeo em `SCANNING` tem um prazo
(`scan_deadline`). Passado o prazo, a saga desiste e compensa. O problema é que o antivírus pode **ainda responder**
depois disso. Esse resultado atrasado não pode "ressuscitar" o vídeo nem aplicar efeito duplicado.

## Como a falha é provocada

1. O `video` passa a esperar só **3 s** pelo antivírus (`SCAN_TIMEOUT_SECONDS=3`; o padrão é 60).
2. Todas as réplicas do scanner são congeladas com `docker pause`, como uma dependência travada que ainda vai
   responder.
3. Um vídeo é enviado. A mensagem `ScanRequested` chega à fila, mas ninguém a processa.
4. Depois que o vídeo expira, o scanner é descongelado (`docker unpause`), analisa o vídeo e publica o resultado
   atrasado.

## O que acontece no sistema

```mermaid
sequenceDiagram
    participant V as video (saga)
    participant S as scanner (congelado)
    V->>S: ScanRequested (deadline = agora + 3 s)
    Note over V: a cada 2 s, ExpireScans procura vídeos vencidos
    Note over V: SCANNING → REJECTED (SCAN_TIMEOUT)<br/>compensação: staging apagado, cota devolvida, dono notificado
    Note over S: docker unpause
    S-->>V: VideoScanned CLEAN (atrasado)
    Note over V: lockVideo espera SCANNING, encontra REJECTED<br/>"late or duplicate scan result discarded": ack sem efeito
```

| Peça | Onde no código |
|---|---|
| Prazo gravado ao pedir o scan | `onQuotaReserved` em [video/saga.go](../../services/video/saga.go) |
| Expiração periódica (a cada 2 s) | `ExpireScans` em [video/saga.go](../../services/video/saga.go), agendado em [video/main.go](../../services/video/main.go) |
| Descarte do resultado atrasado | `onVideoScanned` + `lockVideo` (`SELECT ... FOR UPDATE` e conferência do estado) em [video/saga.go](../../services/video/saga.go) |
| Compensação | `reject` em [video/saga.go](../../services/video/saga.go) |

A expiração e a chegada do resultado disputam a mesma linha com `FOR UPDATE`. Quem chega primeiro decide, e o
outro encontra o vídeo num estado diferente do esperado e não faz nada. Não existe ordem em que o vídeo termine
rejeitado e em revisão ao mesmo tempo.

## Como rodar

```powershell
python scripts/demo/f7_late_response.py           # MiniStack
python scripts/demo/f7_late_response.py --local   # RabbitMQ
```

## O que o roteiro confere

- O vídeo terminou `REJECTED` com motivo `SCAN_TIMEOUT`, a cota foi devolvida, o arquivo foi apagado e o dono foi
  notificado.
- O `video` registrou `late or duplicate scan result discarded` quando o resultado atrasado chegou.
- O status continua `REJECTED` e o vídeo nunca passou por `IN_REVIEW`.

## Como conferir no sistema

```powershell
# Scanner congelado (STATUS "Paused")
docker ps --filter ancestor=streamhub-ministack/scanner:dev

# Descarte do resultado atrasado
docker logs $(docker ps -q --filter ancestor=streamhub-ministack/video:dev) 2>&1 | Select-String "late or duplicate"
```

- Linha do tempo (o roteiro imprime): `SCANNING → REJECTED`, sem `IN_REVIEW`.
- Local: http://localhost:15672 > Queues > `video.events`. O `VideoScanned` atrasado chega depois da expiração e é
  confirmado sem efeito.

## Como a falha é desfeita

No `finally`, o scanner é descongelado e o `SCAN_TIMEOUT_SECONDS` volta a 60. Depois roda a checagem de
sobrevivência.

## Para a apresentação

- **Por que não cancelar o scan em andamento?** Em sistemas distribuídos não dá para garantir o cancelamento de
  uma mensagem já entregue. É mais simples e seguro aceitar que o resultado chegue e descartá-lo pela guarda de
  estado.
- **O resultado atrasado poderia ser aproveitado?** Poderia, mas o usuário já foi notificado da rejeição e a cota
  já foi devolvida. Reabrir o vídeo exigiria outra rodada da saga; para a demo, ele precisa ser enviado de novo.
