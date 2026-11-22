namespace StreamHub.Notification;

public static class NotificationEndpoints
{
    public static IEndpointRouteBuilder MapNotificationEndpoints(this IEndpointRouteBuilder routes)
    {
        routes.MapPost("/follows", async (Follow follow, INotificationStore store, CancellationToken ct) =>
        {
            if (!follow.IsValid)
            {
                return Results.BadRequest(new { error = "invalid follow" });
            }

            await store.FollowAsync(follow, ct);

            return Results.NoContent();
        });

        routes.MapDelete("/follows", async (long followerId, long followeeId, INotificationStore store, CancellationToken ct) =>
        {
            await store.UnfollowAsync(followerId, followeeId, ct);

            return Results.NoContent();
        });

        routes.MapGet("/follows", async (long followerId, INotificationStore store, CancellationToken ct) =>
            Results.Ok(await store.FollowingAsync(followerId, ct)));

        routes.MapGet("/notifications", async (long userId, INotificationStore store, CancellationToken ct) =>
            Results.Ok(await store.ListAsync(userId, ct)));

        routes.MapPost("/notifications/read", async (long userId, INotificationStore store, CancellationToken ct) =>
        {
            await store.MarkReadAsync(userId, ct);

            return Results.NoContent();
        });

        return routes;
    }
}
