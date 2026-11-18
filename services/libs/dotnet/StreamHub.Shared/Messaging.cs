using System.Text.Json;
using Dapper;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Npgsql;

namespace StreamHub.Shared;

/// <summary>
/// Inbox + Outbox. As duas tabelas ficam no banco do próprio serviço e são
/// usadas DENTRO da mesma transação do efeito de negócio.
/// </summary>
public static class Messaging
{
    public const string Schema = """
        CREATE TABLE IF NOT EXISTS processed_messages (
            message_id   TEXT PRIMARY KEY,
            processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
        );
        CREATE TABLE IF NOT EXISTS outbox (
            id           BIGSERIAL PRIMARY KEY,
            message_id   TEXT NOT NULL UNIQUE,
            type         TEXT NOT NULL,
            envelope     JSONB NOT NULL,
            created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
            published_at TIMESTAMPTZ
        );
        """;

    /// <summary>
    /// Registra o messageId (R1). Retorna false se a mensagem já foi processada:
    /// nesse caso o chamador não deve reaplicar o efeito.
    /// </summary>
    public static async Task<bool> TryMarkProcessedAsync(NpgsqlConnection conn, NpgsqlTransaction tx, string messageId) =>
        await conn.ExecuteAsync(
            "INSERT INTO processed_messages(message_id) VALUES (@messageId) ON CONFLICT DO NOTHING",
            new { messageId }, tx) == 1;

    /// <summary>Grava um evento no outbox; o OutboxRelay publica depois.</summary>
    public static Task EnqueueAsync(NpgsqlConnection conn, NpgsqlTransaction tx, Envelope envelope) =>
        conn.ExecuteAsync(
            "INSERT INTO outbox(message_id, type, envelope) VALUES (@MessageId, @Type, @Json::jsonb)",
            new { envelope.MessageId, envelope.Type, Json = JsonSerializer.Serialize(envelope, Envelope.Json) }, tx);

    public static async Task<NpgsqlDataSource> ConnectAsync(string connectionString, string schema, ILogger log, CancellationToken ct = default)
    {
        var dataSource = NpgsqlDataSource.Create(connectionString);
        while (true)
        {
            try
            {
                await using var conn = await dataSource.OpenConnectionAsync(ct);
                await conn.ExecuteAsync(Schema + schema);
                return dataSource;
            }
            catch (Exception ex) when (!ct.IsCancellationRequested)
            {
                log.LogWarning("database not ready ({Error}), retrying in 2s", ex.Message);
                await Task.Delay(2000, ct);
            }
        }
    }
}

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
        var rows = (await conn.QueryAsync<(long Id, string Envelope)>(
            """
            SELECT id, envelope::text FROM outbox WHERE published_at IS NULL
            ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED
            """, transaction: tx)).ToList();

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
            await conn.ExecuteAsync("UPDATE outbox SET published_at = now() WHERE id = @Id", new { row.Id }, tx);
            log.LogInformation("event published {Type} messageId={MessageId} videoId={VideoId}",
                envelope.Type, envelope.MessageId, envelope.CorrelationId);
            published++;
        }
        await tx.CommitAsync(ct);
        return published;
    }
}
