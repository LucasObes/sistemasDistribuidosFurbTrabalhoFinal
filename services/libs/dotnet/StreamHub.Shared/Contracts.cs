namespace StreamHub.Shared;

/// <summary>Espelho em C# de contracts/events/*.schema.json.</summary>
public static class EventTypes
{
    public const string QuotaRequested = "QuotaRequested";
    public const string QuotaReserved = "QuotaReserved";
    public const string QuotaRejected = "QuotaRejected";
    public const string VideoPublished = "VideoPublished";
    public const string VideoRejected = "VideoRejected";
}

public sealed record QuotaRequested(string VideoId, long UserId) : IValidatable
{
    public void Validate()
    {
        if (string.IsNullOrEmpty(VideoId) || UserId <= 0)
            throw new InvalidPayloadException("videoId and userId are required");
    }
}

public sealed record QuotaReserved(string VideoId, long UserId);

public sealed record QuotaRejected(string VideoId, long UserId, string Reason);

public sealed record VideoPublished(string VideoId, long OwnerId, string OwnerName, string Title) : IValidatable
{
    public void Validate()
    {
        if (string.IsNullOrEmpty(VideoId) || OwnerId <= 0)
            throw new InvalidPayloadException("videoId and ownerId are required");
    }
}

public sealed record VideoRejected(string VideoId, long OwnerId, string Title, string Reason, string? Detail) : IValidatable
{
    public void Validate()
    {
        if (string.IsNullOrEmpty(VideoId) || OwnerId <= 0 || string.IsNullOrEmpty(Reason))
            throw new InvalidPayloadException("videoId, ownerId and reason are required");
    }
}
