# syntax=docker/dockerfile:1

# ---- build -------------------------------------------------------------
FROM golang:1.26.11-alpine3.24 AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux GOFLAGS=-trimpath

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/api ./cmd/api && \
    go build -ldflags="-s -w" -o /out/admin ./cmd/admin && \
    mkdir -p /out/storage/public /out/storage/private

# ---- runtime -----------------------------------------------------------
# scratch + static binaries: no shell, no package manager, nothing to exploit.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/api /out/admin /app/
# Pre-create the storage dir owned by the runtime user so a fresh named volume inherits it.
COPY --from=build --chown=65532:65532 /out/storage /data/storage

USER 65532:65532
ENV STORAGE_DIR=/data/storage API_PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s --start-period=20s --retries=5 CMD ["/app/api", "-healthcheck"]
ENTRYPOINT ["/app/api"]
