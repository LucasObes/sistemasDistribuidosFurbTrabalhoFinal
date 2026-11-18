using Dapper;
using Npgsql;
using StreamHub.Shared;

// Serviço de notificações: guarda quem segue quem e gera notificações
// quando um vídeo é publicado (dono + seguidores) ou rejeitado (dono).

var builder = WebApplication.CreateBuilder(args);
await builder.AddStreamHubMessagingAsync(NotificationConsumer.Schema);
builder.Services.AddHostedService<NotificationConsumer>();

var app = builder.Build();

app.MapGet("/health", () => Results.Ok(new { status = "ok", service = "notification" }));

app.MapPost("/follows", async (Follow f, NpgsqlDataSource db) =>
{
    if (f.FollowerId <= 0 || f.FolloweeId <= 0 || f.FollowerId == f.FolloweeId)
        return Results.BadRequest(new { error = "invalid follow" });
    await using var conn = await db.OpenConnectionAsync();
    await conn.ExecuteAsync(
        "INSERT INTO follows(follower_id, followee_id) VALUES (@FollowerId, @FolloweeId) ON CONFLICT DO NOTHING", f);
    return Results.NoContent();
});

app.MapDelete("/follows", async (long followerId, long followeeId, NpgsqlDataSource db) =>
{
    await using var conn = await db.OpenConnectionAsync();
    await conn.ExecuteAsync(
        "DELETE FROM follows WHERE follower_id = @followerId AND followee_id = @followeeId", new { followerId, followeeId });
    return Results.NoContent();
});

app.MapGet("/follows", async (long followerId, NpgsqlDataSource db) =>
{
    await using var conn = await db.OpenConnectionAsync();
    var ids = await conn.QueryAsync<long>(
        "SELECT followee_id FROM follows WHERE follower_id = @followerId", new { followerId });
    return Results.Ok(ids);
});

app.MapGet("/notifications", async (long userId, NpgsqlDataSource db) =>
{
    await using var conn = await db.OpenConnectionAsync();
    var rows = await conn.QueryAsync<NotificationRow>(
        """
        SELECT id, message, link, read, created_at AS CreatedAt
        FROM notifications WHERE user_id = @userId ORDER BY id DESC LIMIT 50
        """, new { userId });
    return Results.Ok(rows);
});

app.MapPost("/notifications/read", async (long userId, NpgsqlDataSource db) =>
{
    await using var conn = await db.OpenConnectionAsync();
    await conn.ExecuteAsync("UPDATE notifications SET read = true WHERE user_id = @userId", new { userId });
    return Results.NoContent();
});

app.Run();

record Follow(long FollowerId, long FolloweeId);

record NotificationRow(long Id, string Message, string? Link, bool Read, DateTime CreatedAt);

sealed class NotificationConsumer(IMessageBus bus, NpgsqlDataSource db, ILogger<NotificationConsumer> log)
    : QueueConsumer(bus, Env.Get("NOTIFICATION_QUEUE", "notification.events"))
{
    public const string Schema = """
        CREATE TABLE IF NOT EXISTS follows (
            follower_id BIGINT NOT NULL,
            followee_id BIGINT NOT NULL,
            PRIMARY KEY (follower_id, followee_id)
        );
        CREATE TABLE IF NOT EXISTS notifications (
            id         BIGSERIAL PRIMARY KEY,
            user_id    BIGINT NOT NULL,
            message    TEXT NOT NULL,
            link       TEXT,
            read       BOOLEAN NOT NULL DEFAULT false,
            created_at TIMESTAMPTZ NOT NULL DEFAULT now()
        );
        CREATE INDEX IF NOT EXISTS notifications_user ON notifications(user_id, id DESC);
        """;

    private static readonly Dictionary<string, string> Reasons = new()
    {
        ["QUOTA_EXCEEDED"] = "cota de vídeos excedida",
        ["VIRUS_FOUND"] = "vírus encontrado no arquivo",
        ["SCAN_ERROR"] = "falha na análise de vírus",
        ["SCAN_TIMEOUT"] = "a análise de vírus demorou demais",
        ["REVIEW_REJECTED"] = "reprovado na revisão humana",
    };

    protected override Task HandleAsync(Envelope envelope, CancellationToken ct) => envelope.Type switch
    {
        EventTypes.VideoPublished => OnPublishedAsync(envelope, envelope.Decode<VideoPublished>(), ct),
        EventTypes.VideoRejected => OnRejectedAsync(envelope, envelope.Decode<VideoRejected>(), ct),
        _ => Task.CompletedTask,
    };

    private Task OnPublishedAsync(Envelope envelope, VideoPublished ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            // Inbox: se o evento chegar 5x, só a primeira gera notificações (F3).
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId))
            {
                log.LogInformation("duplicate {MessageId} ignored (no new notifications)", envelope.MessageId);
                return;
            }
            var link = $"/stream?id={ev.VideoId}";
            await conn.ExecuteAsync(
                "INSERT INTO notifications(user_id, message, link) VALUES (@OwnerId, @Message, @link)",
                new { ev.OwnerId, Message = $"Seu vídeo \"{ev.Title}\" foi publicado!", link }, tx);
            var followers = await conn.ExecuteAsync(
                """
                INSERT INTO notifications(user_id, message, link)
                SELECT follower_id, @Message, @link FROM follows WHERE followee_id = @OwnerId
                """,
                new { ev.OwnerId, Message = $"{ev.OwnerName} publicou \"{ev.Title}\"", link }, tx);
            log.LogInformation("video {VideoId} published: notified owner + {Followers} followers", ev.VideoId, followers);
        }, ct);

    private Task OnRejectedAsync(Envelope envelope, VideoRejected ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId)) return;
            var reason = Reasons.GetValueOrDefault(ev.Reason, ev.Reason);
            if (!string.IsNullOrWhiteSpace(ev.Detail)) reason += $" ({ev.Detail})";
            await conn.ExecuteAsync(
                "INSERT INTO notifications(user_id, message) VALUES (@OwnerId, @Message)",
                new { ev.OwnerId, Message = $"Seu vídeo \"{ev.Title}\" foi rejeitado: {reason}" }, tx);
            log.LogInformation("video {VideoId} rejected ({Reason}): owner notified", ev.VideoId, ev.Reason);
        }, ct);
}
