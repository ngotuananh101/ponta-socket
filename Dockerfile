# syntax=docker/dockerfile:1

FROM node:24-alpine AS frontend
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts || npm ci --ignore-scripts
COPY resources ./resources
COPY vite.config.ts tsconfig.json ./
RUN npm run build

FROM golang:1.27-alpine AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download || go mod download
COPY . .
COPY --from=frontend /app/public/build ./public/build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/server .

FROM alpine:3.22
# dl-cdn is unreachable from some networks, so fall back to official
# Alpine mirrors in order. Override with --build-arg APK_MIRRORS="...".
ARG APK_MIRRORS="https://dl-cdn.alpinelinux.org/alpine https://alpine.global.ssl.fastly.net/alpine https://mirrors.edge.kernel.org/alpine https://dl-4.alpinelinux.org/alpine https://mirror.leaseweb.com/alpine"
RUN ver="v$(cut -d. -f1,2 /etc/alpine-release)"; \
    for mirror in $APK_MIRRORS; do \
      printf '%s\n%s\n' "$mirror/$ver/main" "$mirror/$ver/community" > /etc/apk/repositories; \
      if timeout 30 apk add --no-cache ca-certificates sqlite; then break; fi; \
      echo "apk mirror failed, trying next: $mirror" >&2; \
    done; \
    command -v sqlite3 >/dev/null && test -f /etc/ssl/certs/ca-certificates.crt && adduser -D -H app
WORKDIR /app
COPY --from=backend /app/server ./server
COPY --from=backend /app/public ./public
COPY --from=backend /app/storage ./storage
RUN chown -R app:app /app
USER app
ENV SERVER_HOST=0.0.0.0 SERVER_PORT=8000 APP_ENV=production APP_DEBUG=false
EXPOSE 8000
VOLUME ["/app/storage"]
COPY docker-entrypoint.sh ./docker-entrypoint.sh
# Entrypoint runs idempotent migrate + seed, then the server.
ENTRYPOINT ["./docker-entrypoint.sh"]
