# Ponta Socket

A self-hosted, **Pusher-compatible WebSocket server with a management dashboard**, built on [Laravel Go](https://laravel.com/go).

Laravel Reverb is a fine socket server, but it has no UI: you cannot see who is connected, which channels are occupied, or manage multiple apps without editing config and restarting. Ponta Socket is a standalone app that fills that gap — point any Pusher client (`pusher-js`, Laravel Echo, mobile SDKs) and any Pusher server SDK at it, and manage everything from the dashboard.

## Features (v0.1)

- **Pusher Protocol v7** WebSocket endpoint at `/app/{app_key}`: public, private and presence channels, HMAC channel auth, client events, `pusher:ping/pong`, user sign-in.
- **Signed REST API**: trigger events, batch events, list channels, channel info, presence users, terminate a user's connections.
- **Dashboard** (Inertia + React): overview with live counters, app management (create with secret shown once, rotate secret, enable/disable, allowed origins, per-app limits — all effective without restart), live connections with per-socket disconnect, channels with presence members, and a debug console with a recent-event stream.
- **SQLite by default** for single-node self-hosting; switch to PostgreSQL/MySQL by changing the driver in `bootstrap/app.go` and `DATABASE_URL`.
- Prometheus-style `/metrics`, health check at `/up`, audit log table for admin actions.

## Quickstart

Requirements: Go 1.27+, Node 22+/24+, and the [Laravel CLI](https://laravel.com/go) (`laravel`).

```sh
cp .env.example .env        # then set APP_KEY via: laravel key:generate
laravel migrate
ADMIN_EMAIL=you@example.com ADMIN_PASSWORD='choose-a-strong-one' laravel db:seed
laravel dev                 # server + queue + Vite
```

The seeder creates the admin user from `ADMIN_EMAIL`/`ADMIN_PASSWORD` and (unless `SEED_DEMO_APP=false`) one demo socket app, printing its `app_id`/`key`/`secret` once. You can also create/reset an admin any time:

```sh
laravel admin:create --email=you@example.com --password='...' --name='You'
```

Open the dashboard (default http://localhost:8000), sign in, and manage apps under **Apps**.

Production build:

```sh
npm run build
go build -o app .
SERVER_HOST=0.0.0.0 SERVER_PORT=8000 ./app
```

Or with Docker: `docker compose up --build` (SQLite data persists in the `storage` volume; set `ADMIN_EMAIL`/`ADMIN_PASSWORD`/`APP_KEY` in the environment first, then run migrations/seeding inside the container as shown in `docker-compose.yml`).

## Connecting clients

### pusher-js / Laravel Echo

```js
import Pusher from 'pusher-js';

const pusher = new Pusher('your-app-key', {
    cluster: 'mt1',            // required by pusher-js, ignored when wsHost is set
    wsHost: 'socket.example.com',
    wsPort: 443,
    wssPort: 443,
    forceTLS: true,
    enabledTransports: ['ws', 'wss'],
    authEndpoint: '/broadcasting/auth', // your backend signs private/presence channels
});
```

Laravel Echo with the `reverb` broadcaster works the same way — set `REVERB_HOST`, `REVERB_PORT`, `REVERB_SCHEME` and the `VITE_REVERB_*` values to this server's host/port and the app key from the dashboard.

### Server SDKs (triggering events)

PHP (`pusher/pusher-php-server`), Node (`pusher`), and Laravel's broadcasting `reverb`/`pusher` drivers all work by pointing them at this host with the app's id/key/secret:

```php
$pusher = new Pusher\Pusher($key, $secret, $appId, [
    'host' => 'socket.example.com',
    'port' => 443,
    'scheme' => 'https',
    'useTLS' => true,
]);
$pusher->trigger('public-news', 'headline', ['title' => 'Hello']);
```

Channel authorization stays in **your** backend, exactly as with Pusher/Reverb: sign `socket_id:channel` (private) or `socket_id:channel:channel_data` (presence) with the app secret.

## Architecture

One Go binary, one process:

- **Laravel Go** serves the dashboard (Inertia/React), auth, database (SQLite), migrations and console commands.
- **`sockets/` package** is our own Pusher-protocol hub. It is mounted on **Bare routes** via `route.Handle` (`routes/sockets.go`): `/app/{key}` for WebSockets (route timeout disabled), `/apps/{app_id}/...` for the signed REST API, `/metrics` for Prometheus. Bare routes get no session/CSRF/prefix, and standard handlers receive the request body unread, which the signed API needs.
- The hub lives in `services.Services`, so dashboard handlers and socket handlers share the same live state — that is what makes live connection lists and per-socket disconnect possible.
- Apps are read from the database on connect/subscribe/REST call, so dashboard changes (rotate secret, disable, limits, origins) take effect immediately.

### Why not Laravel Go's built-in Reverb?

Laravel Go ships a Reverb-compatible server (`laravel reverb:start`), but its docs scope it to **local development only**: a separate process, in-memory state, apps configured statically via env/bootstrap, with production pointed at managed Reverb on Laravel Cloud. A dashboard cannot inspect or kick live sockets in that process, nor CRUD apps dynamically — which is the whole point of this product. So the socket core is implemented here, in-process. The wire protocol is still Pusher's, so clients and SDKs don't care.

## Configuration

See `.env.example`. The important ones: `APP_KEY`, `DATABASE_URL` (default `sqlite:storage/database.sqlite`), `SERVER_HOST`/`SERVER_PORT`, `ADMIN_EMAIL`/`ADMIN_PASSWORD` (first-run seeding), `SEED_DEMO_APP`.

## Tests

```sh
go vet ./...
go test ./...          # protocol tests in sockets/, feature tests in tests/feature/
npm run types:check
npm run build
```

## Limitations (v0.1) & roadmap

- **Single node only.** Live state is in-process; horizontal scaling needs Redis pub/sub + shared presence (planned).
- **Laravel Go is beta** (pre-1.0). The framework version is pinned in `go.mod` (`go.laravel.com v0.4.0`); expect breaking changes on upgrade and read the bundled docs in the module before upgrading.
- No webhooks yet (`channel_occupied`, `member_added`, …), no cache channels, no historical metrics/charts (counters are since process start), no teams/RBAC (any dashboard user is an admin), no billing.
- Debug event stream keeps payload previews in memory only (last 200 events), never persisted.
- App secrets are stored in the database (needed to verify HMAC signatures) and shown only once at create/rotate. Protect the database file/volume accordingly.

Roadmap: webhooks, cache channels, Redis scaling, historical metrics + alerts, per-app API tokens, RBAC/teams.
