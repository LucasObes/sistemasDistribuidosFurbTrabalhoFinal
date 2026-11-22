using StreamHub.Shared;

namespace StreamHub.Quota;

public sealed class QuotaMessageHandler(IQuotaStore store) : IMessageHandler
{
    public Task HandleAsync(Envelope envelope, CancellationToken ct) => envelope.Type switch
    {
        EventTypes.QuotaRequested => store.ReserveAsync(envelope, envelope.Decode<QuotaRequested>(), ct),
        EventTypes.VideoPublished => store.ConfirmAsync(envelope, envelope.Decode<VideoPublished>(), ct),
        EventTypes.VideoRejected => store.ReleaseAsync(envelope, envelope.Decode<VideoRejected>(), ct),
        _ => Task.CompletedTask,
    };
}
