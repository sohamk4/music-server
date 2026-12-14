# Stage 1: Build
FROM golang:1.23-alpine AS builder

WORKDIR /app

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /worker ./cmd/worker

# Stage 2: Runtime
FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata ffmpeg \
    && addgroup -S app \
    && adduser -S app -G app \
    && mkdir -p /data

WORKDIR /app

COPY --from=builder /worker ./worker

RUN chown -R app:app /app /data

ENV DB_PATH=/data/music.db
ENV MUSIC_DIR=/data

VOLUME ["/data"]

USER app

ENTRYPOINT ["/worker"]