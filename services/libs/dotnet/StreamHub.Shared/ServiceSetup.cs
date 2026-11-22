using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using Microsoft.Extensions.Options;
using Npgsql;

namespace StreamHub.Shared;

public static class ServiceSetup
{
    public static void AddStreamHub(this IHostApplicationBuilder builder, string schema)
    {
        builder.Logging.ClearProviders();
        builder.Logging.AddSimpleConsole(options =>
        {
            options.SingleLine = true;
            options.TimestampFormat = "HH:mm:ss ";
        });

        builder.Logging.AddFilter("Microsoft", LogLevel.Warning);
        builder.Logging.AddFilter("Microsoft.Hosting.Lifetime", LogLevel.Information);
        builder.Services.AddSingleton(_ => NpgsqlDataSource.Create(Env.Required("DATABASE_URL")));
        builder.Services.AddOptions<BrokerOptions>().Configure(options =>
        {
            options.Driver = Env.Get("BROKER_DRIVER", "rabbitmq");
            options.Url = Env.Required("RABBITMQ_URL");
            options.Exchange = Env.Get("RABBITMQ_EXCHANGE", "events");
        }).Validate(options => options.Driver == "rabbitmq" && Uri.TryCreate(options.Url, UriKind.Absolute, out _),
            "Invalid broker configuration").ValidateOnStart();
        builder.Services.AddSingleton<IMessageBus>(provider => new RabbitMqBus(
            provider.GetRequiredService<IOptions<BrokerOptions>>(),
            provider.GetRequiredService<ILogger<RabbitMqBus>>()));
        builder.Services.AddSingleton<IHostedService>(provider => new SchemaInitializer(
            provider.GetRequiredService<NpgsqlDataSource>(), schema,
            provider.GetRequiredService<ILogger<SchemaInitializer>>()));
        builder.Services.AddHostedService<OutboxRelay>();
        builder.Services.AddHealthChecks().AddCheck<DatabaseHealthCheck>("database");
    }

    public static void AddStreamHubConsumer(this IServiceCollection services, string queue)
    {
        services.AddOptions<QueueOptions>().Configure(options => options.Name = queue)
            .Validate(options => !string.IsNullOrWhiteSpace(options.Name) && options.Prefetch > 0,
                "Queue name and prefetch are required").ValidateOnStart();
        services.AddHostedService<QueueConsumer>();
    }
}
