namespace StreamHub.Quota;

public static class QuotaEndpoints
{
    public static IEndpointRouteBuilder MapQuotaEndpoints(this IEndpointRouteBuilder routes)
    {
        routes.MapGet("/quotas/{userId:long}", async (long userId, IQuotaStore store, CancellationToken ct) =>
        {
            var quota = await store.GetAsync(userId, ct);

            return Results.Ok(new { userId, used = quota.Used, limit = quota.Limit });
        });

        return routes;
    }
}
