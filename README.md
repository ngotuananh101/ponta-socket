# Ponta Socket

A self-hosted, **Pusher-compatible WebSocket server with a management dashboard**, built on [Laravel Go](https://laravel.com/go).

Laravel Reverb is a fine socket server, but it has no UI: you cannot see who is connected, which channels are occupied, or manage multiple apps without editing config and restarting. Ponta Socket is a standalone app that fills that gap — point any Pusher client (`pusher-js`, Laravel Echo, mobile SDKs) and any Pusher server SDK at it, and manage everything from the dashboard.

## Features (v0.2)

- **Pusher Protocol v7** WebSocket endpoint at `/app/{app_key}`: public, private and presence channels, HMAC channel auth, client events, `pusher:ping/pong`, user sign-in.
- **Signed REST API**: trigger events, batch events, list channels, channel info, presence users, terminate a user's connections.
- **Cache channels**: `cache-`, `private-cache-` and `presence-cache-` channels replay the last server-triggered event to new subscribers (see below).
- **Webhooks**: per-app signed webhooks for `channel_occupied`, `channel_vacated`, `member_added`, `member_removed`, `client_event` and `cache_miss`, with retries and a delivery log in the dashboard.
- **Dashboard** (Inertia + React + HeroUI, dark/light): overview with live counters, app management (create with secret shown once, rotate secret, enable/disable, allowed origins, per-app limits, webhook URL + events — all effective without restart), live connections with per-socket disconnect, channels with presence members, webhook deliveries with manual retry, and a debug console with a recent-event stream.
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

## Deploy on a VPS (Docker Compose)

Domain/HTTPS/reverse proxy in front of the app port is your own layer; this
stack only runs the app and publishes one port. The image builds with host
networking (`build.network: host`) because some VPS Docker bridges cannot
reach the internet for package downloads while the host can; only build code
from this repo that way.

```sh
git clone <repo> ponta-socket && cd ponta-socket
cp .env.production.example .env   # fill APP_PORT, APP_URL, APP_KEY, ADMIN_*
docker compose -f docker-compose.prod.yml up -d --build
curl http://localhost:8000/up    # adjust to your APP_PORT
```

Migrations and the first admin seed run automatically on start and are
idempotent — restarts never reset the admin password or data. SQLite lives
in the `storage` volume. Run **exactly one instance** (live socket state and
SQLite are single-node). Update with `git pull` then the same `up -d --build`
command. Point clients at your public host (see below; `wss`/443 if your
proxy terminates TLS).

Backup / restore the SQLite database:

```sh
./scripts/backup.sh              # online .backup into ./backups/, keeps 14
./scripts/restore.sh backups/database-<timestamp>.sqlite
```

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

## Cache channels

Channels named `cache-*`, `private-cache-*` or `presence-cache-*` remember the **last event triggered through the REST API** (single trigger or batch) for **30 minutes**. There is no per-app toggle — the prefix is the opt-in, as in Soketi. Private/presence cache channels use the same HMAC authorization as their non-cache counterparts.

When a client subscribes, it first receives `pusher:subscription_succeeded`, then immediately either the cached event (same event name and data) or a `pusher:cache_miss` event on that channel if nothing is cached or the entry expired. Triggering into a cache channel with no subscribers still populates the cache. Client events never overwrite the cache. Disabling or deleting an app drops its cached events; rotating the secret does not. The cache lives in process memory, so a restart empties it.

## Webhooks

Configure per app in the dashboard (**Apps → Edit**): a webhook URL and which of the six event types to send — `channel_occupied`, `channel_vacated`, `member_added`, `member_removed`, `client_event`, `cache_miss`. `member_added`/`member_removed` fire once per presence user (not per socket); `channel_vacated` fires however the last subscriber leaves, including dashboard disconnect, terminate, and app disable/delete.

Each delivery is a `POST` with a JSON body, signed like Pusher's:

```json
{"time_ms": 1766448000000, "events": [{"name": "channel_occupied", "channel": "public-news"}]}
```

`client_event` entries also carry `event`, `data` (as the client sent it), `socket_id`, and `user_id` on presence channels; `member_added`/`member_removed` carry `user_id`. Headers: `Content-Type: application/json`, `X-Pusher-Key: <app key>`, `X-Pusher-Signature: <hex HMAC-SHA256 of the raw body, keyed with the app secret>`, `User-Agent: ponta-socket/0.2`. Verify before trusting the payload, e.g. in PHP:

```php
$expected = hash_hmac('sha256', $rawBody, $appSecret);
if (!hash_equals($expected, $_SERVER['HTTP_X_PUSHER_SIGNATURE'] ?? '')) {
    http_response_code(401); exit;
}
```

Deliveries are asynchronous (a single in-process queue, so order is preserved) with a 5s timeout per attempt and up to 3 attempts with doubling backoff on network errors, 429 and 5xx; other 4xx responses are not retried. Nothing is sent while the app is disabled, the URL is empty, or the event type is not enabled. Every finished delivery is stored (payload included) and shown under **Webhooks**, where failed deliveries can be retried manually — the stored payload is re-sent to the app's *current* URL, signed with its *current* secret. Only the 500 most recent deliveries per app are kept.

The URL must be `http` or `https`, but private/loopback targets are deliberately allowed: this is self-hosted, and webhooks to `localhost`/LAN services are a primary use case. Only dashboard admins can set webhook URLs, so treat admin access accordingly.

## Architecture

One Go binary, one process:

- **Laravel Go** serves the dashboard (Inertia/React/HeroUI), auth, database (SQLite), migrations and console commands.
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

## Limitations & roadmap

- **Single node only.** Live state is in-process; horizontal scaling needs Redis pub/sub + shared presence (planned).
- **Laravel Go is beta** (pre-1.0). The framework version is pinned in `go.mod` (`go.laravel.com v0.4.0`); expect breaking changes on upgrade and read the bundled docs in the module before upgrading.
- Cache-channel state and the webhook delivery queue live in process memory: a restart empties the cache and drops deliveries still waiting to retry (finished deliveries are in the database). Webhook delivery is single-worker, so a slow receiver delays later webhooks (5s timeout, max 3 attempts each).
- No historical metrics/charts (counters are since process start; `/metrics` includes `socket_webhook_deliveries_total` by app and status), no teams/RBAC (any dashboard user is an admin), no billing.
- Debug event stream keeps payload previews in memory only (last 200 events), never persisted.
- App secrets are stored in the database (needed to verify HMAC signatures) and shown only once at create/rotate. Protect the database file/volume accordingly.

Roadmap: Redis scaling, historical metrics + alerts, per-app API tokens, RBAC/teams.
