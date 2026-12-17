FROM golang:1.27.4-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /app/backend ./cmd/api && \
    CGO_ENABLED=0 go build -o /app/migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -o /app/workflow-worker ./cmd/workflow-worker && \
    CGO_ENABLED=0 go build -o /app/agent-worker ./cmd/agent-worker && \
    CGO_ENABLED=0 go build -o /app/thumbnail-worker ./cmd/thumbnail-worker

FROM alpine:3.21
WORKDIR /app

# the thumbnail worker renders pdf pages and video frames with these
RUN apk add --no-cache ffmpeg poppler-utils

# the binary resolves i18n/ relative to itself in production mode, so it sits beside it at /app
COPY --from=builder /app/backend /app/backend
COPY --from=builder /app/migrate /app/migrate
COPY --from=builder /app/workflow-worker /app/workflow-worker
COPY --from=builder /app/agent-worker /app/agent-worker
COPY --from=builder /app/thumbnail-worker /app/thumbnail-worker
COPY --from=builder /app/internal/platform/i18n /app/i18n

RUN adduser -D bizmate && chown -R bizmate:bizmate /app
USER bizmate

# PORT defaults to 4000 (override and match the probe); use 127.0.0.1, not localhost - alpine resolves it to ::1 but the app binds IPv4.
EXPOSE 4000

# no image-level HEALTHCHECK: one image runs five processes, only the API serves HTTP; compose and k8s probes define their own.

ENTRYPOINT ["/app/backend"]
