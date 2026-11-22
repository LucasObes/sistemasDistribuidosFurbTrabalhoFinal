using StreamHub.Quota;
using StreamHub.Shared;
using Xunit;

namespace StreamHub.Tests;

public sealed class MessageHandlerTests
{
    [Fact]
    public async Task QuotaRoutesReservationConfirmationAndCompensation()
    {
        var store = new QuotaStoreProbe();
        var handler = new QuotaMessageHandler(store);
        var correlation = Guid.NewGuid().ToString();
        await handler.HandleAsync(Envelope.Create(EventTypes.QuotaRequested, correlation,
            new QuotaRequested(correlation, 1)), CancellationToken.None);
        await handler.HandleAsync(Envelope.Create(EventTypes.VideoPublished, correlation,
            new VideoPublished(correlation, 1, "owner", "title")), CancellationToken.None);
        await handler.HandleAsync(Envelope.Create(EventTypes.VideoRejected, correlation,
            new VideoRejected(correlation, 1, "title", "SCAN_ERROR", null)), CancellationToken.None);

        Assert.Equal(["reserve", "confirm", "release"], store.Operations);
    }

    [Fact]
    public async Task InvalidPayloadDoesNotReachPersistence()
    {
        var store = new QuotaStoreProbe();
        var handler = new QuotaMessageHandler(store);
        var envelope = Envelope.Create(EventTypes.QuotaRequested, "correlation", new { title = "invalid" });

        await Assert.ThrowsAsync<InvalidPayloadException>(() => handler.HandleAsync(envelope, CancellationToken.None));
        Assert.Empty(store.Operations);
    }

    [Theory]
    [InlineData(1, 1, false)]
    [InlineData(0, 2, false)]
    [InlineData(1, 2, true)]
    public void FollowRejectsInvalidRelationships(long follower, long followee, bool expected)
    {
        Assert.Equal(expected, new Notification.Follow(follower, followee).IsValid);
    }

    private sealed class QuotaStoreProbe : IQuotaStore
    {
        public List<string> Operations { get; } = [];
        public Task<QuotaSnapshot> GetAsync(long userId, CancellationToken ct) => Task.FromResult(new QuotaSnapshot(0, 10));
        public Task ReserveAsync(Envelope envelope, QuotaRequested request, CancellationToken ct) => Record("reserve");
        public Task ConfirmAsync(Envelope envelope, VideoPublished published, CancellationToken ct) => Record("confirm");
        public Task ReleaseAsync(Envelope envelope, VideoRejected rejected, CancellationToken ct) => Record("release");

        private Task Record(string operation)
        {
            Operations.Add(operation);

            return Task.CompletedTask;
        }
    }
}
