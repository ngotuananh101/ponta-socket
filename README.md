# Ponta Socket

A self-hosted, **Pusher-compatible WebSocket server with a management dashboard**, built on [Laravel Go](https://laravel.com/go).

Laravel Reverb is a fine socket server, but it has no UI: you cannot see who is connected, which channels are occupied, or manage multiple apps without editing config and restarting. Ponta Socket is a standalone app that fills that gap — point any Pusher client (`pusher-js`, Laravel Echo, mobile SDKs) and any Pusher server SDK at it, and manage everything from the dashboard.

## Features (v0.2)

- **Pusher Protocol v7** WebSocket endpoint at `/app/{app_key}`: public, private and presence channels, HMAC channel auth, client events, `pusher:ping/pong`, user sign-in.
- **Signed REST API**: trigger events, batch events, list channels, channel info, presence users, terminate a user's connections.
- **Cache channels**: `cache-`, `private-cache-` and `presence-cache-` channels replay the last server-triggered event to new subscribers (see below).
- **Webhooks**: per-app signed webhooks for `channel_occupied`, `channel_vacated`, `member_added`, `member_removed`, `client_event` and `cache_miss`, with retries and a delivery log in the dashboard.
- **Dashboard** (Inertia + React + HeroUI, dark/light): overview with live counters, app management (create with secret shown once, rotate secret, enable/disable, allowed origins, per-app limits, webhook URL + events — all effective without restart), live connections with per-socket disconnect, channels with presence members, webhook deliveries with manual retry, and a debug console with a recent-event stream.
- **SQLite by default** for single-node self-hosting — no Redis, no external database.
- **Optional Redis scaling**: set `REDIS_URL` (plus a shared PostgreSQL `DATABASE_URL`) and run multiple app nodes behind a load balancer; presence, cache channels and webhook delivery are shared through Redis. See [Scaling with Redis](#scaling-with-redis-multiple-nodes).
- **Role-based access control**: dashboard users are `admin` (full access, including user management under **Users**) or `viewer` (read-only — overview, apps, connections, channels, metrics, alerts, webhooks and the debug stream, with every mutation blocked by the backend with 403). Users that existed before RBAC and the seeded admin default to `admin`; the last admin cannot be demoted or deleted. User/role changes and other admin mutations are written to the audit log with the acting user.
- **Historical metrics**: a sampler snapshots connections/channels/apps and cumulative message/webhook counters into the database (default every 60s, kept 30 days) and the **Metrics** page charts them over 1h/24h/7d/30d with hand-drawn SVG. With Redis scaling exactly one node samples per tick (Redis lock). See [Historical metrics](#historical-metrics).
- **Alerts**: threshold rules over connections, channels, message rate and webhook failures, evaluated on each metrics sample, with firing/resolved webhooks (optional HMAC signing), cooldown anti-spam, and an event history. Admins manage rules under **Alerts**; viewers can read them. See [Alerts](#alerts).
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
stack only runs the app and publishes one port. Every push to `main` builds
the image in GitHub Actions and pushes it to GHCR
(`ghcr.io/ngotuananh101/ponta-socket`, tags `latest` and `sha-<short>`,
linux/amd64 + linux/arm64), so the VPS only pulls — no local build needed.
To build locally instead, add `--build` (the build uses host networking
because some VPS Docker bridges cannot reach the internet for package
downloads while the host can; only build code from this repo that way).
Pin a specific build with `PONTA_IMAGE=ghcr.io/ngotuananh101/ponta-socket:sha-<short>`
in `.env`.

```sh
git clone <repo> ponta-socket && cd ponta-socket
cp .env.production.example .env   # fill APP_PORT, APP_URL, APP_KEY, ADMIN_*
docker compose -f docker-compose.prod.yml up -d
curl http://localhost:8000/up    # adjust to your APP_PORT
```

Migrations and the first admin seed run automatically on start and are
idempotent — restarts never reset the admin password or data. SQLite lives
in the `storage` volume. This default deploy is **single-node**: run one
instance. To run several nodes instead, enable Redis scaling (shared
PostgreSQL required) — see [Scaling with Redis](#scaling-with-redis-multiple-nodes)
below; the single-node command above keeps working unchanged either way.
Update by running the same `up -d` command again — `pull_policy: always`
fetches the newest `latest` image (run `git pull` too when the compose file
or `.env.production.example` changed). Point clients
at your public host (see below; `wss`/443 if your proxy terminates TLS).

Backup / restore the SQLite database:

```sh
./scripts/backup.sh              # online .backup into ./backups/, keeps 14
./scripts/restore.sh backups/database-<timestamp>.sqlite
```

## Scaling with Redis (multiple nodes)

By default Ponta Socket is a single node: live state in process memory,
SQLite on disk, no Redis. Setting **`REDIS_URL`** switches on multi-node
mode, where several identical app instances share state through Redis and
a shared **PostgreSQL** database. Clients and SDKs see no difference.

How it works:

- **Event fanout** between nodes goes over Redis pub/sub: a trigger (or
  client event) received by one node is delivered to subscribers on every
  node.
- **Presence and the node registry** live in Redis with heartbeat/TTL, so
  channel occupancy, presence members and the dashboard's connection list
  cover all nodes, and a dead node's entries expire on their own.
- **Cache channels** store their last event in Redis instead of process
  memory, so any node can replay it and it survives app restarts.
- **Webhooks** are queued on a Redis Stream and delivered by a consumer
  group, so exactly one node sends each delivery (retries included).
- **PostgreSQL is required** in this mode: `DATABASE_URL` must point every
  node at the same Postgres. The framework's sessions, cache and queue
  already use the database driver by default, so they are shared through
  Postgres too — keep `SESSION_DRIVER`/`CACHE_STORE`/`QUEUE_CONNECTION`
  on `database`. All nodes must also share the same `APP_KEY`.

With the production compose stack, Redis and Postgres are included behind
the `scaling` profile (neither publishes a host port). In `.env` set:

```sh
REDIS_URL=redis://redis:6379/0
DATABASE_URL=postgres://ponta_socket:<password>@postgres:5432/ponta_socket
POSTGRES_DB=ponta_socket
POSTGRES_USER=ponta_socket
POSTGRES_PASSWORD=<password>   # same password as in DATABASE_URL
```

then start with the profile:

```sh
docker compose -f docker-compose.prod.yml --profile scaling up -d --build
```

**Change `POSTGRES_PASSWORD`.** The compose file carries a weak default
only so the single-node deploy never breaks on an unset variable (a
required-variable guard would also fire without the profile); never run
the scaling profile with that default. Switching an existing single-node
install over does not migrate its SQLite data — the Postgres database
starts empty, so the admin/apps are seeded fresh unless you move the data
yourself.

To add nodes, run more app instances with the **same environment** (same
`REDIS_URL`, `DATABASE_URL`, `APP_KEY`) — on other hosts, or on the same
host with a different `APP_PORT` — and put them behind your load balancer.
No sticky sessions are needed: any node can serve any dashboard request,
REST trigger or new WebSocket (a live socket naturally stays on the node
it connected to). Start the first node and let its migrations/seed finish
before adding the rest. External Redis/Postgres work too — just point the
URLs at them and keep them authenticated and off the public internet.

If Redis becomes unreachable, nodes **degrade to local-only operation**:
they keep serving their own sockets, cross-node fanout pauses, and they
reconnect automatically when Redis returns. Remaining limits in scaled
mode: metrics counters are kept per node and summed through the registry,
the debug event stream shows only the node you are connected to, and
webhook ordering is not strictly guaranteed across nodes.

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

When a client subscribes, it first receives `pusher:subscription_succeeded`, then immediately either the cached event (same event name and data) or a `pusher:cache_miss` event on that channel if nothing is cached or the entry expired. Triggering into a cache channel with no subscribers still populates the cache. Client events never overwrite the cache. Disabling or deleting an app drops its cached events; rotating the secret does not. In single-node mode the cache lives in process memory, so a restart empties it; with `REDIS_URL` set it lives in Redis, shared across nodes.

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

Deliveries are asynchronous (a single in-process queue in single-node mode, so order is preserved; a Redis Stream consumer group when scaling, where ordering across nodes is not strictly guaranteed) with a 5s timeout per attempt and up to 3 attempts with doubling backoff on network errors, 429 and 5xx; other 4xx responses are not retried. Nothing is sent while the app is disabled, the URL is empty, or the event type is not enabled. Every finished delivery is stored (payload included) and shown under **Webhooks**, where failed deliveries can be retried manually — the stored payload is re-sent to the app's *current* URL, signed with its *current* secret. Only the 500 most recent deliveries per app are kept.

The URL must be `http` or `https`, but private/loopback targets are deliberately allowed: this is self-hosted, and webhooks to `localhost`/LAN services are a primary use case. Only dashboard admins can set webhook URLs, so treat admin access accordingly.

## Historical metrics

The **Metrics** page (sidebar, read-only for viewers) shows live counters plus history charts for connections, channels, message rate (in/out per second) and webhook failure rate over **1h / 24h / 7d / 30d**. A sampler goroutine in the app process writes one `metric_samples` row per interval: connections/channels/apps are gauges at sample time, message and webhook counts are cumulative counters (summed across nodes when scaling; a node restart resets its counters and rate calculations treat the drop as a reset, never as negative traffic). The backend downsamples into fixed buckets per range (30s / 15m / 1h / 6h — gauge averages, counter rates), so charts stay at ~120 points. Samples older than the retention window are pruned on each tick.

```sh
METRICS_SAMPLE_INTERVAL_SECONDS=60   # 0 disables sampling
METRICS_RETENTION_DAYS=30            # minimum 1
```

With Redis scaling, each tick runs under a Redis lock (`ponta-socket:lock:metrics-sampler`, auto-renewed while held), so exactly one node writes each sample; if Redis is unreachable the tick is skipped rather than risking duplicates. Single-node mode always samples. A failed tick (database down, lock lost) is logged and retried next interval — sampling never blocks socket traffic. The Prometheus endpoint remains at `/metrics`; the dashboard page is `/metrics/history` to avoid colliding with it.

## Alerts

The **Alerts** page (sidebar) manages threshold rules over the historical metrics and shows their event history. Viewers can read rules and history; creating, editing, pausing and deleting rules is admin-only (backend-enforced, audited with the acting user). Rules are evaluated on every sampler tick, under the same Redis lock when scaling, so exactly one node evaluates and sends webhooks per tick. Setting `METRICS_SAMPLE_INTERVAL_SECONDS=0` disables alert evaluation too.

A rule has a name, metric, operator (`>`, `≥`, `<`, `≤`), threshold, evaluation window, cooldown, webhook URL, optional signing secret, and an enabled flag:

| Metric | Value compared |
|---|---|
| `connections`, `channels` | Gauge. Window `0` = latest sample; a longer window requires the condition to hold for **every** sample in the window (and enough history to cover it). |
| `messages_in_rate`, `messages_out_rate` | Counter growth over the window, per second (reset-aware). |
| `webhook_failures` | Failed webhook deliveries counted over the window. |

Anti-spam is stateful: a rule sends **one** `firing` webhook when its condition becomes true, nothing more while it stays true, and **one** `resolved` webhook when it clears. After a firing notification it cannot fire again until the cooldown elapses (a breach inside the cooldown is suppressed; if it is still breaching afterwards, it fires then). Pausing, deleting, or editing a firing rule's condition resets it to OK without a resolved webhook. Every transition is stored in `alert_events` with its delivery outcome and pruned with the metrics retention.

Each notification is a `POST` with a JSON body:

```json
{"rule_id": 1, "rule": "High connections", "metric": "connections", "operator": "gt", "threshold": 100, "value": 132, "status": "firing", "window_seconds": 300, "time": "2026-12-22T16:30:00Z"}
```

Headers: `Content-Type: application/json`, `User-Agent: ponta-socket/0.2`, `X-Ponta-Alert-Rule: <id>`, and — when the rule has a secret — `X-Ponta-Signature: <hex HMAC-SHA256 of the raw body, keyed with the rule secret>`. Without a secret the payload is unsigned. The secret is write-only in the dashboard (leave it blank on edit to keep it, or clear it explicitly). Delivery uses a 5s timeout and up to 2 attempts on network errors, 429 and 5xx; other 4xx responses are not retried. A failed delivery is recorded in the history and does **not** re-fire on the next tick. As with app webhooks, private/loopback URLs are allowed on purpose — only admins can create rules, so treat admin access accordingly.

## Architecture

One Go binary — one process by default, or several identical nodes when Redis scaling is enabled (see above):

- **Laravel Go** serves the dashboard (Inertia/React/HeroUI), auth, database (SQLite by default, PostgreSQL when scaling), migrations and console commands.
- **`sockets/` package** is our own Pusher-protocol hub. It is mounted on **Bare routes** via `route.Handle` (`routes/sockets.go`): `/app/{key}` for WebSockets (route timeout disabled), `/apps/{app_id}/...` for the signed REST API, `/metrics` for Prometheus. Bare routes get no session/CSRF/prefix, and standard handlers receive the request body unread, which the signed API needs.
- The hub lives in `services.Services`, so dashboard handlers and socket handlers share the same live state — that is what makes live connection lists and per-socket disconnect possible. With `REDIS_URL` set, hubs on different nodes additionally sync through Redis (pub/sub fanout, presence/registry, cache channels, webhook stream).
- Apps are read from the database on connect/subscribe/REST call, so dashboard changes (rotate secret, disable, limits, origins) take effect immediately.

### Why not Laravel Go's built-in Reverb?

Laravel Go ships a Reverb-compatible server (`laravel reverb:start`), but its docs scope it to **local development only**: a separate process, in-memory state, apps configured statically via env/bootstrap, with production pointed at managed Reverb on Laravel Cloud. A dashboard cannot inspect or kick live sockets in that process, nor CRUD apps dynamically — which is the whole point of this product. So the socket core is implemented here, in-process. The wire protocol is still Pusher's, so clients and SDKs don't care.

## Configuration

See `.env.example`. The important ones: `APP_KEY`, `DATABASE_URL` (default `sqlite:storage/database.sqlite`; must be a shared Postgres when scaling), `REDIS_URL` (empty = single-node; set it to enable [multi-node scaling](#scaling-with-redis-multiple-nodes)), `SERVER_HOST`/`SERVER_PORT`, `ADMIN_EMAIL`/`ADMIN_PASSWORD` (first-run seeding), `SEED_DEMO_APP`, `METRICS_SAMPLE_INTERVAL_SECONDS`/`METRICS_RETENTION_DAYS` (historical metrics + alerts).

## Tests

```sh
go vet ./...
go test ./...          # protocol tests in sockets/, feature tests in tests/feature/
npm run types:check
npm run build
```

## Limitations & roadmap

- **Laravel Go is beta** (pre-1.0). The framework version is pinned in `go.mod` (`go.laravel.com v0.4.0`); expect breaking changes on upgrade and read the bundled docs in the module before upgrading.
- In single-node mode, cache-channel state and the webhook delivery queue live in process memory: a restart empties the cache and drops deliveries still waiting to retry (finished deliveries are in the database). With Redis scaling both move to Redis. Single-node webhook delivery is single-worker, so a slow receiver delays later webhooks (5s timeout, max 3 attempts each); in scaled mode ordering across nodes is not strictly guaranteed.
- In scaled mode, metrics counters are per node (summed through the Redis registry) and the debug event stream shows only the node you are connected to.
- Historical metrics are whole-server only (no per-app history or charts), sampled at one fixed interval; alert rules likewise watch whole-server metrics only. Live counters on the Overview are still since process start. No teams (roles are global: admin/viewer), no billing.
- Debug event stream keeps payload previews in memory only (last 200 events), never persisted.
- App secrets are stored in the database (needed to verify HMAC signatures) and shown only once at create/rotate. Protect the database file/volume accordingly.

Roadmap: ~~RBAC~~, ~~historical metrics + alerts~~ (done), per-app API tokens, teams.
