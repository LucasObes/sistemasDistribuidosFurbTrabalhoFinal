FROM golang:1.26-alpine AS build
WORKDIR /src
COPY libs/go/ ./libs/go/
COPY scanner/ ./scanner/
WORKDIR /src/scanner
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go mod download && CGO_ENABLED=0 go build -o /out/scanner .

FROM alpine:3.22
COPY --from=build /out/scanner /usr/local/bin/scanner
HEALTHCHECK --interval=10s --start-period=30s --start-interval=1s --timeout=3s --retries=5 CMD wget -qO- http://localhost:8090/health || exit 1
ENTRYPOINT ["scanner"]
