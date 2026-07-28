# syntax=docker/dockerfile:1.7

FROM node:24-alpine AS web-builder

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build


FROM golang:1.25-alpine AS go-builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist

RUN CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/st-preset \
    ./cmd/server


FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=go-builder /out/st-preset /usr/local/bin/st-preset

ENV ST_PRESET_LISTEN=0.0.0.0:8080 \
    ST_PRESET_DATA=/app/data \
    TZ=Asia/Shanghai

EXPOSE 8080

ENTRYPOINT ["st-preset"]
