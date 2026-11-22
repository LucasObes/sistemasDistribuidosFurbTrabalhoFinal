using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Options;

namespace StreamHub.Shared;

public sealed class QueueOptions
{
    public string Name { get; set; } = string.Empty;
    public ushort Prefetch { get; set; } = 10;
}

// O hosted service é singleton; cada entrega recebe seu próprio escopo de DI.
public sealed class QueueConsumer(
    IMessageBus bus,
    IServiceScopeFactory scopes,
    IOptions<QueueOptions> options) : BackgroundService
{
    protected override async Task ExecuteAsync(CancellationToken stoppingToken)
    {
        await bus.SubscribeAsync(options.Value.Name, options.Value.Prefetch, DispatchAsync, stoppingToken);
        await Task.Delay(Timeout.InfiniteTimeSpan, stoppingToken);
    }

    private async Task DispatchAsync(Envelope envelope, CancellationToken ct)
    {
        await using var scope = scopes.CreateAsyncScope();
        var handler = scope.ServiceProvider.GetRequiredService<IMessageHandler>();

        await handler.HandleAsync(envelope, ct);
    }
}
