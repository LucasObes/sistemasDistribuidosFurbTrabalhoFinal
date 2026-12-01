using StreamHub.Notification;
using StreamHub.Shared;

var builder = WebApplication.CreateBuilder(args);
builder.AddStreamHub(PostgresNotificationStore.Schema);
builder.Services.AddScoped<INotificationStore, PostgresNotificationStore>();
builder.Services.AddScoped<IMessageHandler, NotificationMessageHandler>();
builder.Services.AddStreamHubConsumer(Env.Get("NOTIFICATION_QUEUE", "notification.events"));

var app = builder.Build();
app.MapStreamHubHealth("notification");
app.MapNotificationEndpoints();
app.Run();
