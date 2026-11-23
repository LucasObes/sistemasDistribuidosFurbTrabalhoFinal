using Amazon.SimpleNotificationService;
using Amazon.SimpleNotificationService.Model;
using Amazon.SQS;
using Amazon.SQS.Model;
using Microsoft.Extensions.Logging;
using System.Text.Json;

namespace StreamHub.Shared;

/// <summary>
/// Publica em tópicos SNS por tipo de evento e consome filas SQS provisionadas externamente.
/// A mensagem só é apagada depois que o handler confirma a transação. Em caso de falha ela volta
/// para a fila após SQS_RETRY_DELAY_SECONDS; a fila manda para a DLQ após o limite de recebimentos.
/// </summary>
public sealed class SqsBus(
    IAmazonSQS queues,
    IAmazonSimpleNotificationService topics,
    ILogger<SqsBus> log) : IMessageBus
{
    private const string ReceiveCount = "ApproximateReceiveCount";
    // Long poll curto: o emulador pode entregar uma mensagem ao long poll de uma tarefa já encerrada.
    private const int LongPollSeconds = 5;
    private readonly string _topicPrefix = Env.Required("SNS_TOPIC_PREFIX");
    private readonly int _visibilitySeconds = int.Parse(Env.Get("SQS_VISIBILITY_SECONDS", "30"));
    private readonly int _retryDelaySeconds = int.Parse(Env.Get("SQS_RETRY_DELAY_SECONDS", "3"));

    public async Task PublishAsync(Envelope envelope, CancellationToken ct)
    {
        await topics.PublishAsync(new PublishRequest
        {
            TopicArn = _topicPrefix + envelope.Type,
            Message = JsonSerializer.Serialize(envelope, Envelope.Json)
        }, ct);
    }

    // Consome até o host parar; reconecta sozinho se o MiniStack/SQS ficar fora do ar (R6).
    public async Task SubscribeAsync(string queue, ushort prefetch,
        Func<Envelope, CancellationToken, Task> handler, CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            try
            {
                var resolved = await queues.GetQueueUrlAsync(new GetQueueUrlRequest { QueueName = queue.Replace('.', '-') }, ct);

                log.LogInformation("consuming {Queue}", queue);

                while (!ct.IsCancellationRequested)
                {
                    var response = await queues.ReceiveMessageAsync(new ReceiveMessageRequest
                    {
                        QueueUrl = resolved.QueueUrl,
                        MaxNumberOfMessages = 1,
                        WaitTimeSeconds = LongPollSeconds,
                        VisibilityTimeout = _visibilitySeconds,
                        MessageSystemAttributeNames = [ReceiveCount]
                    }, ct);

                    foreach (var message in response.Messages ?? [])
                    {
                        await ProcessAsync(queue, resolved.QueueUrl, message, handler, ct);
                    }
                }
            }
            catch (OperationCanceledException) when (ct.IsCancellationRequested) { return; }
            catch (Exception ex)
            {
                log.LogWarning("broker connection lost on {Queue} ({Error}), reconnecting in 2s", queue, ex.Message);
                await Task.Delay(TimeSpan.FromSeconds(2), ct);
            }
        }
    }

    private async Task ProcessAsync(string queue, string url, Message message,
        Func<Envelope, CancellationToken, Task> handler, CancellationToken ct)
    {
        using var work = CancellationTokenSource.CreateLinkedTokenSource(ct);
        var heartbeat = RenewAsync(url, message.ReceiptHandle, work);
        var attempt = message.Attributes?.GetValueOrDefault(ReceiveCount) ?? "?";
        Envelope? envelope = null;

        try
        {
            envelope = JsonSerializer.Deserialize<Envelope>(message.Body, Envelope.Json);

            if (envelope is null || string.IsNullOrWhiteSpace(envelope.MessageId) || string.IsNullOrWhiteSpace(envelope.Type))
            {
                throw new InvalidPayloadException("invalid envelope");
            }

            await handler(envelope, work.Token);
            work.Token.ThrowIfCancellationRequested();
            await queues.DeleteMessageAsync(new DeleteMessageRequest
            {
                QueueUrl = url, ReceiptHandle = message.ReceiptHandle
            }, ct);
        }
        catch (Exception ex)
        {
            if (!ct.IsCancellationRequested)
            {
                log.LogError("message failed on {Queue} (type={Type}, messageId={MessageId}, attempt={Attempt}): {Error}. " +
                              "It will be redelivered, then sent to the DLQ after the limit.",
                    queue, envelope?.Type ?? "?", envelope?.MessageId ?? "?", attempt, ex.Message);
            }

            // Também no desligamento: libera a mensagem para outra réplica na hora.
            await RetryLaterAsync(url, message.ReceiptHandle);
        }
        finally
        {
            await work.CancelAsync();
            await heartbeat;
        }
    }

    // Devolve a mensagem à fila depois de um atraso curto, em vez de esperar a visibilidade inteira.
    private async Task RetryLaterAsync(string url, string receipt)
    {
        try
        {
            using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(5));

            await queues.ChangeMessageVisibilityAsync(new ChangeMessageVisibilityRequest
            {
                QueueUrl = url, ReceiptHandle = receipt, VisibilityTimeout = _retryDelaySeconds
            }, timeout.Token);
        }
        catch (Exception ex)
        {
            log.LogWarning("could not shorten visibility ({Error}); message returns after the visibility timeout", ex.Message);
        }
    }

    // Renova a visibilidade enquanto o handler trabalha, para outra réplica não pegar a mesma mensagem.
    private async Task RenewAsync(string url, string receipt, CancellationTokenSource work)
    {
        try
        {
            using var timer = new PeriodicTimer(TimeSpan.FromSeconds(Math.Max(_visibilitySeconds / 3, 1)));

            while (await timer.WaitForNextTickAsync(work.Token))
            {
                await queues.ChangeMessageVisibilityAsync(new ChangeMessageVisibilityRequest
                {
                    QueueUrl = url, ReceiptHandle = receipt, VisibilityTimeout = _visibilitySeconds
                }, work.Token);
            }
        }
        catch (OperationCanceledException) when (work.IsCancellationRequested) { }
        catch (Exception ex)
        {
            log.LogWarning("SQS visibility renewal failed: {Error}", ex.Message);
            await work.CancelAsync();
        }
    }
}
