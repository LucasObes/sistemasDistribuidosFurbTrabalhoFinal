using Dapper;
using Npgsql;
using StreamHub.Shared;

namespace StreamHub.Notification;

public sealed class PostgresNotificationStore(NpgsqlDataSource db, ILogger<PostgresNotificationStore> log) : INotificationStore
{
    public async Task FollowAsync(Follow follow, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        await conn.ExecuteAsync(new CommandDefinition(
            "INSERT INTO follows(follower_id, followee_id) VALUES (@FollowerId, @FolloweeId) ON CONFLICT DO NOTHING",
            follow, cancellationToken: ct));
    }

    public async Task UnfollowAsync(long followerId, long followeeId, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        await conn.ExecuteAsync(new CommandDefinition(
            "DELETE FROM follows WHERE follower_id = @followerId AND followee_id = @followeeId",
            new { followerId, followeeId }, cancellationToken: ct));
    }

    public async Task<IEnumerable<long>> FollowingAsync(long followerId, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);

        return await conn.QueryAsync<long>(new CommandDefinition(
            "SELECT followee_id FROM follows WHERE follower_id = @followerId", new { followerId }, cancellationToken: ct));
    }

    public async Task<IEnumerable<NotificationRow>> ListAsync(long userId, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);

        return await conn.QueryAsync<NotificationRow>(new CommandDefinition(
            "SELECT id, message, link, read, created_at AS CreatedAt FROM notifications WHERE user_id = @userId ORDER BY id DESC LIMIT 50",
            new { userId }, cancellationToken: ct));
    }

    public async Task MarkReadAsync(long userId, CancellationToken ct)
    {
        await using var conn = await db.OpenConnectionAsync(ct);
        await conn.ExecuteAsync(new CommandDefinition(
            "UPDATE notifications SET read = true WHERE user_id = @userId", new { userId }, cancellationToken: ct));
    }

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

    public Task OnPublishedAsync(Envelope envelope, VideoPublished ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            // Inbox: se o evento chegar 5x, só a primeira gera notificações (F3).

            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId, ct))
            {
                log.LogInformation("duplicate {MessageId} ignored (no new notifications)", envelope.MessageId);
                return;
            }

            var link = $"/stream?id={ev.VideoId}";
            await conn.ExecuteAsync(new CommandDefinition(
                "INSERT INTO notifications(user_id, message, link) VALUES (@OwnerId, @Message, @link)",
                new { ev.OwnerId, Message = $"Seu vídeo \"{ev.Title}\" foi publicado!", link }, tx, cancellationToken: ct));
            var followers = await conn.ExecuteAsync(new CommandDefinition(
                """
                INSERT INTO notifications(user_id, message, link)
                SELECT follower_id, @Message, @link FROM follows WHERE followee_id = @OwnerId
                """,
                new { ev.OwnerId, Message = $"{ev.OwnerName} publicou \"{ev.Title}\"", link }, tx, cancellationToken: ct));
            log.LogInformation("video {VideoId} published: notified owner + {Followers} followers", ev.VideoId, followers);
        }, ct);

    public Task OnRejectedAsync(Envelope envelope, VideoRejected ev, CancellationToken ct) =>
        db.InTransactionAsync(async (conn, tx) =>
        {
            if (!await Messaging.TryMarkProcessedAsync(conn, tx, envelope.MessageId, ct))
            {
                return;
            }

            var reason = Reasons.GetValueOrDefault(ev.Reason, ev.Reason);

            if (!string.IsNullOrWhiteSpace(ev.Detail))
            {
                reason += $" ({ev.Detail})";
            }

            await conn.ExecuteAsync(new CommandDefinition(
                "INSERT INTO notifications(user_id, message) VALUES (@OwnerId, @Message)",
                new { ev.OwnerId, Message = $"Seu vídeo \"{ev.Title}\" foi rejeitado: {reason}" }, tx, cancellationToken: ct));
            log.LogInformation("video {VideoId} rejected ({Reason}): owner notified", ev.VideoId, ev.Reason);
        }, ct);
}
