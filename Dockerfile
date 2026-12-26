FROM golang:1.27-alpine AS builder

WORKDIR /app

# Copy the go.mod and go.sum files
COPY go.mod go.sum ./

# Download all dependencies
RUN go mod download

# Copy the source code
COPY . .

# Build a static binary
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o api ./cmd/api

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appuser \
    && adduser -S -G appuser appuser

WORKDIR /app

COPY --from=builder /app/api ./api

RUN mkdir -p /data && chown -R appuser:appuser /data /app

ENV DB_NAME=/data/kallpa.db

USER appuser

VOLUME ["/data"]

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${PORT:-8080}/health" || exit 1

CMD ["./api"]
