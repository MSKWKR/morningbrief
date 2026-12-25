# syntax=docker/dockerfile:1

FROM node:22-alpine AS web-build
WORKDIR /web
COPY web/package*.json ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /app/moku ./cmd/moku

FROM alpine:3.24
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata

ENV TZ=Asia/Taipei
WORKDIR /app
COPY --from=go-build /app/moku /app/moku
COPY --from=web-build /web/dist /app/web

# Run as an unprivileged numeric UID/GID so read-only / non-root enforcement
# can verify it without /etc/passwd lookups. Only /data needs to be writable
# (chown 10001:10001 on the host).
RUN addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app
USER 10001:10001

EXPOSE 8787

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8787/health || exit 1

ENTRYPOINT ["/app/moku"]
CMD ["serve"]
