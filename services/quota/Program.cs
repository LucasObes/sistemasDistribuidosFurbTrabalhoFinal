using StreamHub.Quota;
using StreamHub.Shared;

var builder = WebApplication.CreateBuilder(args);
builder.AddStreamHub(PostgresQuotaStore.Schema);
builder.Services.AddOptions<QuotaOptions>()
    .Configure(options => options.Limit = builder.Configuration.GetValue<int?>("QUOTA_LIMIT") ?? 10)
    .Validate(options => options.Limit > 0, "QUOTA_LIMIT must be positive")
    .ValidateOnStart();
builder.Services.AddScoped<IQuotaStore, PostgresQuotaStore>();
builder.Services.AddScoped<IMessageHandler, QuotaMessageHandler>();
builder.Services.AddStreamHubConsumer(Env.Get("QUOTA_QUEUE", "quota.events"));

var app = builder.Build();
app.MapStreamHubHealth("quota");
app.MapQuotaEndpoints();
app.Run();
