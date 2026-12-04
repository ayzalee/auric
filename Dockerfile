# Auric — multi-stage Dockerfile.
#
# Builder: Go 1.27 (module says go 1.26; the 1.27 toolchain builds it).
# CGO is disabled: the app uses modernc.org/sqlite, a pure-Go SQLite
# driver, so the binary is fully static.
# Final image: distroless static (nonroot) — it ships CA certificates,
# which the WhatsApp TLS/WebSocket connection needs, and nothing else.
# There is no shell in the final image, so no healthcheck command is
# wired here; orchestrators should probe GET /healthz over HTTP.

FROM golang:1.27-bookworm AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/auric-server ./cmd/server \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/auric ./cmd/cli \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/auric-migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /app/auric-server /app/auric-server
COPY --from=builder /app/auric /app/auric
COPY --from=builder /app/auric-migrate /app/auric-migrate

# Defaults; override with environment (see .env.example). The data
# directory holds both SQLite files and must be a persisted volume.
ENV AURIC_HTTP_ADDR=:8080
ENV AURIC_DATA_DIR=/data
ENV AURIC_DB_PATH=/data/auric.db
ENV AURIC_WHATSAPP_DB_PATH=/data/whatsmeow.db
ENV AURIC_LOG_LEVEL=info

EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["/app/auric-server"]
