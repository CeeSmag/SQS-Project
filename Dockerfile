# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

WORKDIR /src

# Copy module metadata first to preserve Docker layer caching across code edits.
COPY go.mod go.sum* ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/ ./web/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.21

# apk upgrade pulls 3.21 security fixes (e.g. busybox, zlib) that land in the
# package repo before the alpine:3.21 base tag is refreshed.
RUN apk upgrade --no-cache \
  && apk add --no-cache ca-certificates wget \
  && addgroup -S -g 65532 nonroot \
  && adduser -S -D -H -u 65532 -G nonroot -s /sbin/nologin nonroot

WORKDIR /app

# Root owns the read-only binary; the app runs as nonroot and cannot modify it.
COPY --from=builder /out/server /app/server

# Numeric UID:GID so Kubernetes runAsNonRoot can verify it without /etc/passwd.
USER 65532:65532

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:${PORT:-8080}/healthz || exit 1

ENTRYPOINT ["/app/server"]
