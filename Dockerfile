# Этап 1: сборка Go-приложения
FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bot .

# Этап 2: runtime-образ с yt-dlp и ffmpeg
FROM alpine:3.20

RUN apk add --no-cache ca-certificates ffmpeg python3 py3-pip yt-dlp

WORKDIR /app
COPY --from=builder /bot /app/bot

CMD ["/app/bot"]