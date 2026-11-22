namespace StreamHub.Shared;

public interface IMessageHandler
{
    Task HandleAsync(Envelope envelope, CancellationToken ct);
}
