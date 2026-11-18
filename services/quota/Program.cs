using Dapper;
using Npgsql;
using StreamHub.Shared;

// Serviço de cota: cada usuário pode ter no máximo QUOTA_LIMIT vídeos (reservados + publicados).
// A reserva é atômica (UPDATE ... WHERE used < limit), então 100 uploads simultâneos
// nunca passam do limite (F5).

var builder = WebApplication.CreateBuilder(args);
await builder.AddStreamHubMessagingAsync(QuotaConsumer.Schema);
builder.Services.AddHostedService<QuotaConsumer>();

var app = builder.Build();

app.MapGet("/health", () => Results.Ok(new { status = "ok", service = "quota" }));

app.MapGet("/quotas/{userId:long}", async (long userId, NpgsqlDataSource db) =>
{
    await using var conn = await db.OpenConnectionAsync();
    var row = await conn.QuerySingleOrDefaultAsync<QuotaRow>(
        "SELECT used, quota_limit AS limit FROM quotas WHERE user_id = @userId", new { userId });
    return Results.Ok(new { userId, used = row?.Used ?? 0, limit = row?.Limit ?? QuotaConsumer.DefaultLimit });
});

app.Run();

sealed record QuotaRow(int Used, int Limit);

sealed class QuotaConsumer(IMessageBus bus, NpgsqlDataSource db, ILogger<QuotaConsumer> log)
    : QueueConsumer(bus, Env.Get("QUOTA_QUEUE", "quota.events"))
{
    public static readonly int DefaultLimit = int.Parse(Env.Get("QUOTA_LIMIT", "10"));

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

    protected override Task HandleAsync(Envelope envelope, CancellationToken ct) => envelope.Type switch
    {
        EventTypes.QuotaRequested => ReserveAsync(envelope, envelope.Decode<QuotaRequested>(), ct),
        EventTypes.VideoPublished => ConfirmAsync(envelope, envelope.Decode<VideoPublished>(), ct),
        EventTypes.VideoRejected => ReleaseAsync(envelope, envelope.Decode<VideoRejected>(), ct),
        _ => Task.CompletedTask,
    };

    private Task ReserveAsync(Envelope envelope, QuotaRequested req, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId))
            {
                log.LogInformation("duplicate {MessageId} ignored", envelope.MessageId);
                return;
            }

            await conn.ExecuteAsync(
                "INSERT INTO quotas(user_id, quota_limit) VALUES (@UserId, @DefaultLimit) ON CONFLICT DO NOTHING",
                new { req.UserId, DefaultLimit }, tx);

            // Linha travada pelo UPDATE: reservas concorrentes do mesmo usuário são serializadas aqui.
            var used = await conn.QuerySingleOrDefaultAsync<int?>(
                "UPDATE quotas SET used = used + 1 WHERE user_id = @UserId AND used < quota_limit RETURNING used",
                new { req.UserId }, tx);

            if (used is not null)
            {
                await conn.ExecuteAsync(
                    "INSERT INTO reservations(video_id, user_id, status) VALUES (@VideoId, @UserId, 'RESERVED')",
                    new { req.VideoId, req.UserId }, tx);
                await Messaging.EnqueueAsync(conn, tx, Envelope.Create(EventTypes.QuotaReserved, envelope.CorrelationId,
                    new QuotaReserved(req.VideoId, req.UserId)));
                log.LogInformation("quota reserved video={VideoId} user={UserId} used={Used}", req.VideoId, req.UserId, used);
            }
            else
            {
                await Messaging.EnqueueAsync(conn, tx, Envelope.Create(EventTypes.QuotaRejected, envelope.CorrelationId,
                    new QuotaRejected(req.VideoId, req.UserId, "QUOTA_EXCEEDED")));
                log.LogInformation("quota exceeded video={VideoId} user={UserId}", req.VideoId, req.UserId);
            }
        }, ct);

    private Task ConfirmAsync(Envelope envelope, VideoPublished ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId)) return;
            await conn.ExecuteAsync(
                "UPDATE reservations SET status = 'CONFIRMED' WHERE video_id = @VideoId", new { ev.VideoId }, tx);
            log.LogInformation("quota confirmed video={VideoId}", ev.VideoId);
        }, ct);

    // Compensação: vídeo rejeitado devolve a cota. Sem reserva (rejeição por cota) = nada a fazer.
    private Task ReleaseAsync(Envelope envelope, VideoRejected ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId)) return;
            var userId = await conn.QuerySingleOrDefaultAsync<long?>(
                "DELETE FROM reservations WHERE video_id = @VideoId AND status = 'RESERVED' RETURNING user_id",
                new { ev.VideoId }, tx);
            if (userId is null) return;
            await conn.ExecuteAsync(
                "UPDATE quotas SET used = used - 1 WHERE user_id = @userId AND used > 0", new { userId }, tx);
            log.LogInformation("quota released video={VideoId} user={UserId}", ev.VideoId, userId);
        }, ct);
}
