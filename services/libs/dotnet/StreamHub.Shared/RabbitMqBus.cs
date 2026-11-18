using System.Text;
using System.Text.Json;
using Microsoft.Extensions.Logging;
using RabbitMQ.Client;
using RabbitMQ.Client.Events;

namespace StreamHub.Shared;

/// <summary>
/// RabbitMQ com AutomaticRecovery: se o broker cair, a biblioteca reconecta
/// e recria os consumidores sozinha (R6). A topologia vem de
/// infra/rabbitmq/definitions.json, então aqui não declaramos filas.
/// </summary>
public sealed class RabbitMqBus(string url, string exchange) : IMessageBus, IAsyncDisposable
{
    private readonly SemaphoreSlim _lock = new(1, 1);
    private IConnection? _connection;
    private IChannel? _publishChannel;
    private ILogger _log = Microsoft.Extensions.Logging.Abstractions.NullLogger.Instance;

    public void UseLogger(ILogger log) => _log = log;

    private async Task<IConnection> ConnectionAsync(CancellationToken ct)
    {
        if (_connection is not null) return _connection;
        var factory = new ConnectionFactory
        {
            Uri = new Uri(url),
            AutomaticRecoveryEnabled = true,
            TopologyRecoveryEnabled = true,
            NetworkRecoveryInterval = TimeSpan.FromSeconds(3),
        };
        while (true)
        {
            try
            {
                _connection = await factory.CreateConnectionAsync(ct);
                _connection.ConnectionShutdownAsync += (_, e) =>
                {
                    _log.LogWarning("broker connection lost ({Reason}), auto-recovering...", e.ReplyText);
                    return Task.CompletedTask;
                };
                _connection.RecoverySucceededAsync += (_, _) =>
                {
                    _log.LogInformation("broker connection recovered");
                    return Task.CompletedTask;
                };
                return _connection;
            }
            catch (Exception ex) when (!ct.IsCancellationRequested)
            {
                _log.LogWarning("broker not reachable ({Error}), retrying in 3s", ex.Message);
                await Task.Delay(3000, ct);
            }
        }
    }

    public async Task PublishAsync(Envelope envelope, CancellationToken ct)
    {
        await _lock.WaitAsync(ct);
        try
        {
            var connection = await ConnectionAsync(ct);
            _publishChannel ??= await connection.CreateChannelAsync(
                new CreateChannelOptions(publisherConfirmationsEnabled: true, publisherConfirmationTrackingEnabled: true),
                ct);
            var props = new BasicProperties
            {
                MessageId = envelope.MessageId,
                CorrelationId = envelope.CorrelationId,
                Type = envelope.Type,
                ContentType = "application/json",
                DeliveryMode = DeliveryModes.Persistent,
            };
            var body = JsonSerializer.SerializeToUtf8Bytes(envelope, Envelope.Json);
            // Com confirmações ativadas, este await só termina quando o broker confirma.
            await _publishChannel.BasicPublishAsync(exchange, envelope.Type, mandatory: false, props, body, ct);
        }
        finally
        {
            _lock.Release();
        }
    }

    public async Task SubscribeAsync(string queue, ushort prefetch, Func<Envelope, CancellationToken, Task> handler, CancellationToken ct)
    {
        IChannel channel;
        await _lock.WaitAsync(ct);
        try
        {
            var connection = await ConnectionAsync(ct);
            channel = await connection.CreateChannelAsync(cancellationToken: ct);
        }
        finally
        {
            _lock.Release();
        }
        await channel.BasicQosAsync(0, prefetch, false, ct);

        var consumer = new AsyncEventingBasicConsumer(channel);
        consumer.ReceivedAsync += async (_, ea) =>
        {
            var attempt = DeliveryCount(ea.BasicProperties) + 1;
            Envelope? envelope = null;
            try
            {
                envelope = JsonSerializer.Deserialize<Envelope>(ea.Body.Span, Envelope.Json);
                if (envelope is null || string.IsNullOrEmpty(envelope.Type) || string.IsNullOrEmpty(envelope.MessageId))
                    throw new InvalidPayloadException("invalid envelope");
                await handler(envelope, ct);
                await channel.BasicAckAsync(ea.DeliveryTag, false, ct);
            }
            catch (Exception ex)
            {
                _log.LogError("message failed on {Queue} (type={Type}, messageId={MessageId}, attempt={Attempt}): {Error}. " +
                              "It will be redelivered, then sent to the DLQ after the limit.",
                    queue, envelope?.Type ?? "?", envelope?.MessageId ?? "?", attempt, ex.Message);
                try
                {
                    // reject (e não nack): desde o RabbitMQ 4.3 só o reject conta para o x-delivery-limit.
                    await channel.BasicRejectAsync(ea.DeliveryTag, requeue: true, ct);
                }
                catch (Exception rejectEx)
                {
                                    _log.LogWarning("reject failed (connection lost?): {Error}", rejectEx.Message);
                }
            }
        };
        await channel.BasicConsumeAsync(queue, autoAck: false, consumer, ct);
        _log.LogInformation("consuming {Queue}", queue);
    }

    private static long DeliveryCount(IReadOnlyBasicProperties props) =>
        props.Headers is not null && props.Headers.TryGetValue("x-delivery-count", out var v)
            ? v switch { long l => l, int i => i, _ => 0 }
            : 0;

    public async ValueTask DisposeAsync()
    {
        if (_publishChannel is not null) await _publishChannel.DisposeAsync();
        if (_connection is not null) await _connection.DisposeAsync();
    }
}
