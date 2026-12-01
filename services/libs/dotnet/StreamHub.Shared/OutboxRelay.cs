using System.Text.Json;
using Dapper;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Npgsql;

namespace StreamHub.Shared;

/// <summary>
/// Publica o que está no outbox. Se o broker estiver fora, nada é marcado como
/// publicado e tudo é tentado de novo; quando ele volta, o outbox drena (F6).
/// </summary>
public sealed class OutboxRelay(NpgsqlDataSource db, IMessageBus bus, ILogger<OutboxRelay> log) : BackgroundService
{
    protected override async Task ExecuteAsync(CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            try
            {
                while (await RelayBatchAsync(ct) > 0) { }
            }
            catch (Exception ex) when (!ct.IsCancellationRequested)
            {
                log.LogWarning("outbox relay: publish failed, will retry ({Error})", ex.Message);
            }

            await Task.Delay(500, ct);
        }
    }

    private async Task<int> RelayBatchAsync(CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        await using var tx = await conn.BeginTransactionAsync(ct);
        var rows = (await conn.QueryAsync<(long Id, string Envelope)>(new CommandDefinition(
            """
            SELECT id, envelope::text FROM outbox WHERE published_at IS NULL
            ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED
            """, transaction: tx, cancellationToken: ct))).ToList();

        var published = 0;

        foreach (var row in rows)
        {
            var envelope = JsonSerializer.Deserialize<Envelope>(row.Envelope, Envelope.Json)!;
            using var timeout = CancellationTokenSource.CreateLinkedTokenSource(ct);
            timeout.CancelAfter(TimeSpan.FromSeconds(5));

            try
            {
                await bus.PublishAsync(envelope, timeout.Token);
            }
            catch when (published > 0)
            {
                break; // confirma os que já saíram
            }

            await conn.ExecuteAsync(new CommandDefinition("UPDATE outbox SET published_at = now() WHERE id = @Id", new { row.Id }, tx, cancellationToken: ct));
            log.LogInformation("event published {Type} messageId={MessageId} videoId={VideoId}",
                envelope.Type, envelope.MessageId, envelope.CorrelationId);
            published++;
        }

        await tx.CommitAsync(ct);
        return published;
    }
}
