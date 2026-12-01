FROM golang:1.26-alpine AS build
WORKDIR /src
COPY libs/go/ ./libs/go/
COPY video/ ./video/
WORKDIR /src/video
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go mod download && CGO_ENABLED=0 go build -o /out/video .

FROM alpine:3.22
COPY --from=build /out/video /usr/local/bin/video
EXPOSE 8081
HEALTHCHECK --interval=10s --start-period=30s --start-interval=1s --timeout=3s --retries=5 CMD wget -qO- http://localhost:8081/health || exit 1
ENTRYPOINT ["video"]
