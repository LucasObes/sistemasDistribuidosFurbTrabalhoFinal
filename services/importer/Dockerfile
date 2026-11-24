FROM golang:1.26-alpine AS build
WORKDIR /src
COPY libs/go/ ./libs/go/
COPY importer/ ./importer/
WORKDIR /src/importer
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go mod download && CGO_ENABLED=0 go build -o /out/importer .

# Runtime em Debian: yt-dlp (binário standalone) + ffmpeg para juntar vídeo e áudio
# + deno, o runtime JS que o yt-dlp exige para extrair todos os formatos do YouTube.
FROM debian:trixie-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ffmpeg ca-certificates curl \
 && rm -rf /var/lib/apt/lists/* \
 && curl -fsSL -o /usr/local/bin/yt-dlp https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux \
 && chmod +x /usr/local/bin/yt-dlp
COPY --from=denoland/deno:bin /deno /usr/local/bin/deno
COPY --from=build /out/importer /usr/local/bin/importer
HEALTHCHECK --interval=10s --start-period=30s --start-interval=1s --timeout=3s --retries=5 CMD curl -fsS http://localhost:8084/health || exit 1
ENTRYPOINT ["importer"]
