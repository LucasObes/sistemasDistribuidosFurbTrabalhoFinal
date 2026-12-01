# Contratos de mensagens

Toda mensagem vai para o exchange **topic `events`** com routing key = `type`, embrulhada no
[envelope](envelope.schema.json). Os payloads estão em [`events/`](events).

| Evento | Produtor | Consumidor(es) | Fila |
|---|---|---|---|
| QuotaRequested | video | quota | `quota.events` |
| QuotaReserved | quota | video | `video.events` |
| QuotaRejected | quota | video | `video.events` |
| ScanRequested | video | scanner (N réplicas, competindo) | `scanner.scan-requested` |
| VideoScanned | scanner | video | `video.events` |
| VideoPublished | video | notification **e** quota | `notification.events`, `quota.events` |
| VideoRejected | video | notification **e** quota | `notification.events`, `quota.events` |
| ImportRequested | importer (API) | importer (workers) | `importer.import-requested` |

Além das mensagens, o importer chama o video-service por HTTP (`POST /videos`) com o header
`Idempotency-Key: <importId>`: se o mesmo pedido chegar de novo, o video-service devolve o vídeo já criado.

Todas as filas são *quorum queues* com `x-delivery-limit: 3`. Uma mensagem que falha 3 vezes
vai para `<fila>.dlq` (exchange `dlx`). Topologia em [`infra/rabbitmq/definitions.json`](../infra/rabbitmq/definitions.json).

**Modo MiniStack (SNS/SQS, modo da defesa):** o mesmo envelope e os mesmos consumidores. Cada tipo de evento é um
tópico SNS `streamhub-<Tipo>` (no lugar da routing key), e cada fila da tabela vira uma fila SQS com hífens no lugar
dos pontos (ex.: `quota.events` → `quota-events`), assinante dos tópicos que consome, com DLQ `<fila>-dlq` no 4º
recebimento. Topologia em [`infra/ministack/provision.py`](../infra/ministack/provision.py).

Exemplo:

```json
{
  "messageId": "6f1c...",
  "correlationId": "a2b9...  (id do vídeo)",
  "type": "VideoPublished",
  "version": 1,
  "occurredAt": "2026-11-25T19:00:00Z",
  "payload": { "videoId": "a2b9...", "ownerId": 2, "ownerName": "ana", "title": "Meu vídeo" }
}
```
