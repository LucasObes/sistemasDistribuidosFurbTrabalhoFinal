using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Options;
using StreamHub.Shared;
using Xunit;

namespace StreamHub.Tests;

public sealed class QueueConsumerTests
{
    [Fact]
    public async Task EachDeliveryGetsAnIndependentScopeWhichIsDisposed()
    {
        var bus = new BusProbe();
        var handlers = new List<HandlerProbe>();
        var services = new ServiceCollection();
        services.AddScoped<IMessageHandler>(_ =>
        {
            var handler = new HandlerProbe();
            handlers.Add(handler);

            return handler;
        });

        await using var provider = services.BuildServiceProvider(new ServiceProviderOptions
        {
            ValidateScopes = true,
            ValidateOnBuild = true,
        });

        using var consumer = new QueueConsumer(bus, provider.GetRequiredService<IServiceScopeFactory>(),
            Options.Create(new QueueOptions { Name = "test" }));

        await consumer.StartAsync(CancellationToken.None);
        var dispatch = await bus.Subscribed.Task.WaitAsync(TimeSpan.FromSeconds(5));
        var envelope = Envelope.Create("test", "correlation", new { });

        await dispatch(envelope, CancellationToken.None);
        await dispatch(envelope, CancellationToken.None);
        await consumer.StopAsync(CancellationToken.None);

        Assert.Equal(2, handlers.Count);
        Assert.NotSame(handlers[0], handlers[1]);
        Assert.All(handlers, handler => Assert.True(handler.Disposed));
    }

    private sealed class HandlerProbe : IMessageHandler, IDisposable
    {
        public bool Disposed { get; private set; }

        public Task HandleAsync(Envelope envelope, CancellationToken ct) => Task.CompletedTask;
        public void Dispose() => Disposed = true;
    }

    private sealed class BusProbe : IMessageBus
    {
        public TaskCompletionSource<Func<Envelope, CancellationToken, Task>> Subscribed { get; } = new();
        public Task PublishAsync(Envelope envelope, CancellationToken ct) => Task.CompletedTask;
        public Task SubscribeAsync(string queue, ushort prefetch, Func<Envelope, CancellationToken, Task> handler, CancellationToken ct)
        {
            Subscribed.SetResult(handler);

            return Task.CompletedTask;
        }
    }
}
