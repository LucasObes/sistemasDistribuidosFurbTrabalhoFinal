using Amazon.SimpleNotificationService;
using Amazon.SimpleNotificationService.Model;
using Amazon.SQS;
using Amazon.SQS.Model;
using Microsoft.Extensions.Logging;
using System.Text.Json;

namespace StreamHub.Shared;

public sealed class SqsBus(
    IAmazonSQS queues,
    IAmazonSimpleNotificationService topics,
    ILogger<SqsBus> log) : IMessageBus
{
    private readonly string _topicPrefix = Env.Required("SNS_TOPIC_PREFIX");
    private const int VisibilitySeconds = 60;

    public async Task PublishAsync(Envelope envelope, CancellationToken ct)
    {
        await topics.PublishAsync(new PublishRequest
        {
            TopicArn = _topicPrefix + envelope.Type,
            Message = JsonSerializer.Serialize(envelope, Envelope.Json)
        }, ct);
    }

    public async Task SubscribeAsync(string queue, ushort prefetch,
        Func<Envelope, CancellationToken, Task> handler, CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            try
            {
                var resolved = await queues.GetQueueUrlAsync(new GetQueueUrlRequest { QueueName = queue.Replace('.', '-') }, ct);

                while (!ct.IsCancellationRequested)
                {
                    var response = await queues.ReceiveMessageAsync(new ReceiveMessageRequest
                    {
                        QueueUrl = resolved.QueueUrl,
                        MaxNumberOfMessages = 1,
                        WaitTimeSeconds = 20,
                        VisibilityTimeout = VisibilitySeconds
                    }, ct);

                    foreach (var message in response.Messages ?? [])
                    {
                        await ProcessAsync(resolved.QueueUrl, message, handler, ct);
                    }
                }
            }
            catch (OperationCanceledException) when (ct.IsCancellationRequested) { return; }
            catch (Exception ex)
            {
                log.LogWarning(ex, "SQS consumer retry on {Queue}", queue);
                await Task.Delay(TimeSpan.FromSeconds(2), ct);
            }
        }
    }

    private async Task ProcessAsync(string url, Message message,
        Func<Envelope, CancellationToken, Task> handler, CancellationToken ct)
    {
        using var work = CancellationTokenSource.CreateLinkedTokenSource(ct);
        var heartbeat = RenewAsync(url, message.ReceiptHandle, work);

        try
        {
            var envelope = JsonSerializer.Deserialize<Envelope>(message.Body, Envelope.Json);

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
        catch (Exception ex) when (!ct.IsCancellationRequested)
        {
            log.LogError(ex, "SQS message failed; awaiting redelivery on {Queue}", url);
        }
        finally
        {
            await work.CancelAsync();
            await heartbeat;
        }
    }

    private async Task RenewAsync(string url, string receipt, CancellationTokenSource work)
    {
        try
        {
            using var timer = new PeriodicTimer(TimeSpan.FromSeconds(20));

            while (await timer.WaitForNextTickAsync(work.Token))
            {
                await queues.ChangeMessageVisibilityAsync(new ChangeMessageVisibilityRequest
                {
                    QueueUrl = url, ReceiptHandle = receipt, VisibilityTimeout = VisibilitySeconds
                }, work.Token);
            }
        }
        catch (OperationCanceledException) when (work.IsCancellationRequested) { }
        catch (Exception ex)
        {
            log.LogWarning(ex, "SQS visibility renewal failed");
            await work.CancelAsync();
        }
    }
}
