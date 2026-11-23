FROM mcr.microsoft.com/dotnet/sdk:10.0 AS dotnet-test
WORKDIR /src
COPY libs/dotnet ./libs/dotnet
COPY quota ./quota
COPY notification ./notification
COPY tests/StreamHub.Tests ./tests/StreamHub.Tests
RUN dotnet test tests/StreamHub.Tests/StreamHub.Tests.csproj --nologo

FROM golang:1.26 AS go-test
WORKDIR /src
COPY libs/go ./libs/go
COPY video ./video
COPY scanner ./scanner
COPY importer ./importer
COPY loadtest ./loadtest
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eu; for module in libs/go video scanner importer loadtest; do \
        (cd "$module" && go test -race ./... && go vet ./...); \
    done
