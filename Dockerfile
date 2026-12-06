# Stage 1: Build
FROM golang:1.27-alpine AS builder

WORKDIR /app

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /seed ./cmd/seed
RUN CGO_ENABLED=0 GOOS=linux go build -o /server ./cmd/server

# Stage 2: Runtime
FROM alpine:3.22

# ffmpeg provides ffprobe (Alpine has no standalone ffprobe package).
RUN apk add --no-cache ca-certificates ffmpeg \
    && addgroup -S app \
    && adduser -S app -G app \
    && mkdir -p /data

WORKDIR /app

COPY --from=builder /seed ./seed
COPY --from=builder /server ./server
COPY docker-entrypoint.sh ./

RUN chmod +x ./docker-entrypoint.sh \
    && chown -R app:app /app /data

ENV DB_PATH=/data/music.db
ENV HTTP_ADDR=:8080

VOLUME ["/data"]

USER app

EXPOSE 8080

ENTRYPOINT ["./docker-entrypoint.sh"]