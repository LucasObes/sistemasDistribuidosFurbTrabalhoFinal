using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Npgsql;

namespace StreamHub.Shared;

/// <summary>Registra banco, broker, outbox relay e o consumidor da fila do serviço.</summary>
public static class ServiceSetup
{
    public static async Task AddStreamHubMessagingAsync(this IHostApplicationBuilder builder, string schema)
    {
        builder.Logging.ClearProviders();
        builder.Logging.AddSimpleConsole(o => { o.SingleLine = true; o.TimestampFormat = "HH:mm:ss "; });
        builder.Logging.AddFilter("Microsoft", LogLevel.Warning);
        builder.Logging.AddFilter("Microsoft.Hosting.Lifetime", LogLevel.Information);

        using var loggerFactory = LoggerFactory.Create(b => b.AddSimpleConsole(o => o.SingleLine = true));
        var log = loggerFactory.CreateLogger("startup");
        var db = await Messaging.ConnectAsync(Env.Required("DATABASE_URL"), schema, log);
        builder.Services.AddSingleton(db);
        builder.Services.AddSingleton<IMessageBus>(sp =>
        {
            var bus = MessageBusFactory.FromEnvironment();
            if (bus is RabbitMqBus rabbit) rabbit.UseLogger(sp.GetRequiredService<ILogger<RabbitMqBus>>());
            return bus;
        });
        builder.Services.AddHostedService<OutboxRelay>();
    }
}

/// <summary>Consome uma fila e repassa cada mensagem para o handler do serviço.</summary>
public abstract class QueueConsumer(IMessageBus bus, string queue) : BackgroundService
{
    protected override Task ExecuteAsync(CancellationToken ct) =>
        bus.SubscribeAsync(queue, prefetch: 10, HandleAsync, ct);

    protected abstract Task HandleAsync(Envelope envelope, CancellationToken ct);
}

public static class Db
{
    /// <summary>Abre conexão + transação, executa e faz commit.</summary>
    public static async Task InTransactionAsync(this NpgsqlDataSource db, Func<NpgsqlConnection, NpgsqlTransaction, Task> work, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        await using var tx = await conn.BeginTransactionAsync(ct);
        await work(conn, tx);
        await tx.CommitAsync(ct);
    }
}
