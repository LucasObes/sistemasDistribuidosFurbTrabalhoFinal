FROM golang:1.26-alpine AS build
WORKDIR /src
COPY loadtest/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /out/loadtest .

FROM alpine:3.22
COPY --from=build /out/loadtest /usr/local/bin/loadtest
EXPOSE 8085
HEALTHCHECK --interval=10s --timeout=3s CMD wget -qO- http://localhost:8085/health || exit 1
ENTRYPOINT ["loadtest"]
