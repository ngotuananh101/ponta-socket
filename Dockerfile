# syntax=docker/dockerfile:1

FROM node:24-alpine AS frontend
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY resources ./resources
COPY vite.config.ts tsconfig.json ./
RUN npm run build

FROM golang:1.27-alpine AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /app/public/build ./public/build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/server .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -H app
WORKDIR /app
COPY --from=backend /app/server ./server
COPY --from=backend /app/public ./public
COPY --from=backend /app/storage ./storage
RUN chown -R app:app /app
USER app
ENV SERVER_HOST=0.0.0.0 SERVER_PORT=8000 APP_ENV=production APP_DEBUG=false
EXPOSE 8000
VOLUME ["/app/storage"]
# Migrations/seeding are explicit deploy steps, e.g.:
#   docker compose run --rm app ./server migrate --force
#   docker compose run --rm app ./server db:seed --force
CMD ["./server"]
