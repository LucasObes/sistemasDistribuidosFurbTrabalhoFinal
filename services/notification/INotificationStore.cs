using StreamHub.Shared;

namespace StreamHub.Notification;

public interface INotificationStore
{
    Task FollowAsync(Follow follow, CancellationToken ct);
    Task UnfollowAsync(long followerId, long followeeId, CancellationToken ct);
    Task<IEnumerable<long>> FollowingAsync(long followerId, CancellationToken ct);
    Task<IEnumerable<NotificationRow>> ListAsync(long userId, CancellationToken ct);
    Task MarkReadAsync(long userId, CancellationToken ct);
    Task OnPublishedAsync(Envelope envelope, VideoPublished published, CancellationToken ct);
    Task OnRejectedAsync(Envelope envelope, VideoRejected rejected, CancellationToken ct);
}

public sealed record Follow(long FollowerId, long FolloweeId)
{
    public bool IsValid => FollowerId > 0 && FolloweeId > 0 && FollowerId != FolloweeId;
}

public sealed record NotificationRow(long Id, string Message, string? Link, bool Read, DateTime CreatedAt);
