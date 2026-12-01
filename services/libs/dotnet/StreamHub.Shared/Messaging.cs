using System.Text.Json;
using Dapper;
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
    public static async Task<bool> TryMarkProcessedAsync(NpgsqlConnection conn, NpgsqlTransaction tx, string messageId, CancellationToken ct = default) =>
        await conn.ExecuteAsync(new CommandDefinition(
            "INSERT INTO processed_messages(message_id) VALUES (@messageId) ON CONFLICT DO NOTHING",
            new { messageId }, tx, cancellationToken: ct)) == 1;

    /// <summary>Grava um evento no outbox; o OutboxRelay publica depois.</summary>
    public static Task EnqueueAsync(NpgsqlConnection conn, NpgsqlTransaction tx, Envelope envelope, CancellationToken ct = default) =>
        conn.ExecuteAsync(new CommandDefinition(
            "INSERT INTO outbox(message_id, type, envelope) VALUES (@MessageId, @Type, @Json::jsonb)",
            new { envelope.MessageId, envelope.Type, Json = JsonSerializer.Serialize(envelope, Envelope.Json) }, tx, cancellationToken: ct));

}
