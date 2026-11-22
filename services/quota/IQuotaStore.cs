using StreamHub.Shared;

namespace StreamHub.Quota;

// Cada alteração inclui inbox, efeito e outbox na mesma transação do banco.
public interface IQuotaStore
{
    Task<QuotaSnapshot> GetAsync(long userId, CancellationToken ct);
    Task ReserveAsync(Envelope envelope, QuotaRequested request, CancellationToken ct);
    Task ConfirmAsync(Envelope envelope, VideoPublished published, CancellationToken ct);
    Task ReleaseAsync(Envelope envelope, VideoRejected rejected, CancellationToken ct);
}

public sealed record QuotaSnapshot(int Used, int Limit);

public sealed class QuotaOptions
{
    public int Limit { get; set; } = 10;
}
