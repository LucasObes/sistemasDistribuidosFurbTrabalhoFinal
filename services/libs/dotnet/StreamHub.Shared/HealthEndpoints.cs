using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Diagnostics.HealthChecks;
using Microsoft.AspNetCore.Http;
using Microsoft.AspNetCore.Routing;
using Microsoft.Extensions.Diagnostics.HealthChecks;

namespace StreamHub.Shared;

public static class HealthEndpoints
{
    public static IEndpointRouteBuilder MapStreamHubHealth(this IEndpointRouteBuilder routes, string service)
    {
        routes.MapHealthChecks("/health", new HealthCheckOptions
        {
            ResponseWriter = (context, report) => context.Response.WriteAsJsonAsync(new
            {
                status = report.Status == HealthStatus.Healthy ? "ok" : "unhealthy",
                service,
            }, context.RequestAborted),
        });

        return routes;
    }
}
