using Dapper;
using Npgsql;
using StreamHub.Shared;

namespace StreamHub.Quota;

public sealed class PostgresQuotaStore(NpgsqlDataSource db, Microsoft.Extensions.Options.IOptions<QuotaOptions> options, ILogger<PostgresQuotaStore> log) : IQuotaStore
{
    private int DefaultLimit => options.Value.Limit;

    public async Task<QuotaSnapshot> GetAsync(long userId, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        var row = await conn.QuerySingleOrDefaultAsync<QuotaSnapshot>(new CommandDefinition(
            "SELECT used, quota_limit AS limit FROM quotas WHERE user_id = @userId", new { userId }, cancellationToken: ct));

        return row ?? new QuotaSnapshot(0, DefaultLimit);
    }

    public const string Schema = """
        CREATE TABLE IF NOT EXISTS quotas (
            user_id     BIGINT PRIMARY KEY,
            used        INT NOT NULL DEFAULT 0,
            quota_limit INT NOT NULL
        );
        CREATE TABLE IF NOT EXISTS reservations (
            video_id   TEXT PRIMARY KEY,
            user_id    BIGINT NOT NULL,
            status     TEXT NOT NULL,  -- RESERVED | CONFIRMED
            created_at TIMESTAMPTZ NOT NULL DEFAULT now()
        );
        """;

    public Task ReserveAsync(Envelope envelope, QuotaRequested req, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId, ct))
            {
                log.LogInformation("duplicate {MessageId} ignored", envelope.MessageId);
                return;
            }

            await conn.ExecuteAsync(new CommandDefinition(
                "INSERT INTO quotas(user_id, quota_limit) VALUES (@UserId, @DefaultLimit) ON CONFLICT DO NOTHING",
                new { req.UserId, DefaultLimit }, tx, cancellationToken: ct));

            // Linha travada pelo UPDATE: reservas concorrentes do mesmo usuário são serializadas aqui.
            var used = await conn.QuerySingleOrDefaultAsync<int?>(new CommandDefinition(
                "UPDATE quotas SET used = used + 1 WHERE user_id = @UserId AND used < quota_limit RETURNING used",
                new { req.UserId }, tx, cancellationToken: ct));

            if (used is not null)
            {
                await conn.ExecuteAsync(new CommandDefinition(
                    "INSERT INTO reservations(video_id, user_id, status) VALUES (@VideoId, @UserId, 'RESERVED')",
                    new { req.VideoId, req.UserId }, tx, cancellationToken: ct));
                await Messaging.EnqueueAsync(conn, tx, Envelope.Create(EventTypes.QuotaReserved, envelope.CorrelationId,
                    new QuotaReserved(req.VideoId, req.UserId)), ct);
                log.LogInformation("quota reserved video={VideoId} user={UserId} used={Used}", req.VideoId, req.UserId, used);
            }
            else
            {
                await Messaging.EnqueueAsync(conn, tx, Envelope.Create(EventTypes.QuotaRejected, envelope.CorrelationId,
                    new QuotaRejected(req.VideoId, req.UserId, "QUOTA_EXCEEDED")), ct);
                log.LogInformation("quota exceeded video={VideoId} user={UserId}", req.VideoId, req.UserId);
            }
        }, ct);

    public Task ConfirmAsync(Envelope envelope, VideoPublished ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId, ct))
            {
                return;
            }

            await conn.ExecuteAsync(new CommandDefinition(
                "UPDATE reservations SET status = 'CONFIRMED' WHERE video_id = @VideoId", new { ev.VideoId }, tx, cancellationToken: ct));
            log.LogInformation("quota confirmed video={VideoId}", ev.VideoId);
        }, ct);

    // Compensação: vídeo rejeitado devolve a cota. Sem reserva (rejeição por cota) = nada a fazer.
    public Task ReleaseAsync(Envelope envelope, VideoRejected ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId, ct))
            {
                return;
            }

            var userId = await conn.QuerySingleOrDefaultAsync<long?>(new CommandDefinition(
                "DELETE FROM reservations WHERE video_id = @VideoId AND status = 'RESERVED' RETURNING user_id",
                new { ev.VideoId }, tx, cancellationToken: ct));

            if (userId is null)
            {
                return;
            }

            await conn.ExecuteAsync(new CommandDefinition(
                "UPDATE quotas SET used = used - 1 WHERE user_id = @userId AND used > 0", new { userId }, tx, cancellationToken: ct));
            log.LogInformation("quota released video={VideoId} user={UserId}", ev.VideoId, userId);
        }, ct);
}
