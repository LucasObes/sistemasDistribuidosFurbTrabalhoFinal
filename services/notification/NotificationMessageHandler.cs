using StreamHub.Shared;

namespace StreamHub.Notification;

public sealed class NotificationMessageHandler(INotificationStore store) : IMessageHandler
{
    public Task HandleAsync(Envelope envelope, CancellationToken ct) => envelope.Type switch
    {
        EventTypes.VideoPublished => store.OnPublishedAsync(envelope, envelope.Decode<VideoPublished>(), ct),
        EventTypes.VideoRejected => store.OnRejectedAsync(envelope, envelope.Decode<VideoRejected>(), ct),
        _ => Task.CompletedTask,
    };
}
