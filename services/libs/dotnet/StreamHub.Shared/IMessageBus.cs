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

public static class MessageBusFactory
{
    public static IMessageBus FromEnvironment()
    {
        var driver = Environment.GetEnvironmentVariable("BROKER_DRIVER") ?? "rabbitmq";
        return driver switch
        {
            "rabbitmq" => new RabbitMqBus(
                Env.Required("RABBITMQ_URL"),
                Env.Get("RABBITMQ_EXCHANGE", "events")),
            _ => throw new InvalidOperationException($"unknown BROKER_DRIVER '{driver}'"),
        };
    }
}

public static class Env
{
    public static string Get(string key, string fallback) =>
        Environment.GetEnvironmentVariable(key) is { Length: > 0 } v ? v : fallback;

    public static string Required(string key) =>
        Environment.GetEnvironmentVariable(key) is { Length: > 0 } v
            ? v
            : throw new InvalidOperationException($"missing env var {key}");
}
