FROM mcr.microsoft.com/dotnet/sdk:10.0 AS build
WORKDIR /src
COPY libs/dotnet ./libs/dotnet
COPY quota ./quota
RUN dotnet publish quota/Quota.csproj -c Release -o /app

FROM mcr.microsoft.com/dotnet/aspnet:10.0
RUN apt-get update && apt-get install -y --no-install-recommends curl && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /app .
ENV ASPNETCORE_URLS=http://+:8082
EXPOSE 8082
HEALTHCHECK --interval=5s --start-period=30s --start-interval=1s --timeout=3s --retries=10 CMD curl -fs http://localhost:8082/health || exit 1
ENTRYPOINT ["dotnet", "Quota.dll"]
