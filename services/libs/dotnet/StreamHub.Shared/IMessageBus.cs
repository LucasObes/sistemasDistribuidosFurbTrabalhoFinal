namespace StreamHub.Shared;

/// <summary>
/// Estratégia de mensageria. O código de negócio só conhece esta interface;
/// a implementação (RabbitMQ hoje) é escolhida por BROKER_DRIVER.
/// </summary>
public interface IMessageBus
{
    /// <summary>Só retorna depois que o broker confirmou o recebimento.</summary>
    Task PublishAsync(Envelope envelope, CancellationToken ct);

    /// <summary>
    /// Consome a fila. Exceção no handler = mensagem reentregue (DLQ após o limite).
    /// Reconecta sozinho se o broker cair.
    /// </summary>
    Task SubscribeAsync(string queue, ushort prefetch, Func<Envelope, CancellationToken, Task> handler, CancellationToken ct);
}
