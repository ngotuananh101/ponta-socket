package services

import (
	"context"
	"net/http"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/model"

	"app/models"
	"app/sockets"
)

// Services holds the application's shared services. The socket hub lives
// here so Bare-route handlers and dashboard handlers share one instance
// (and therefore one view of live connections) in the same process.
type Services struct {
	Hub *sockets.Hub

	// First-run seeding inputs (see database/seeders).
	AdminEmail    string
	AdminPassword string
	SeedDemoApp   bool

	// Historical metrics sampler (see metrics.go). Interval 0
	// disables sampling; retention is clamped to at least a day.
	MetricsInterval  time.Duration
	MetricsRetention time.Duration

	// AlertHTTPClient sends alert webhooks; nil uses a 5s-timeout
	// default. Tests point it at a local receiver.
	AlertHTTPClient *http.Client
}

func New(env *config.Env, app *laravel.App) Services {
	intervalSeconds := env.Int("METRICS_SAMPLE_INTERVAL_SECONDS", 60)
	if intervalSeconds < 0 {
		intervalSeconds = 0
	}
	retentionDays := env.Int("METRICS_RETENTION_DAYS", 30)
	if retentionDays < 1 {
		retentionDays = 1
	}
	svc := Services{
		Hub: sockets.New(sockets.Config{
			WebhookRecorder: webhookRecorder{ctx: app.Context(context.Background())},
			// Empty REDIS_URL = single-node; set it (with a shared
			// Postgres DATABASE_URL) to scale across instances.
			RedisURL: env.String("REDIS_URL"),
			NodeID:   env.String("PONTA_NODE_ID"),
		}, appLookup{}),
		AdminEmail:       env.String("ADMIN_EMAIL"),
		AdminPassword:    env.String("ADMIN_PASSWORD"),
		SeedDemoApp:      env.String("SEED_DEMO_APP", "true") == "true",
		MetricsInterval:  time.Duration(intervalSeconds) * time.Second,
		MetricsRetention: time.Duration(retentionDays) * 24 * time.Hour,
	}
	// The sampler runs in-process beside the hub. Tests drive
	// MetricsTick directly instead of racing a background goroutine.
	if env.String("APP_ENV") != "testing" {
		svc.startMetricsSampler(app.Context(context.Background()))
	}
	return svc
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// appLookup resolves socket apps from the database on every call, so
// dashboard changes (rotate secret, disable, limits) take effect for
// new connections and subscribes without a restart.
type appLookup struct{}

func (appLookup) ByKey(ctx context.Context, key string) (sockets.App, bool) {
	app, err := model.Query[models.SocketApp]().WhereEq("key", key).First(ctx)
	if err != nil {
		return sockets.App{}, false
	}
	return toSocketsApp(app), true
}

func (appLookup) ByID(ctx context.Context, id string) (sockets.App, bool) {
	app, err := model.Query[models.SocketApp]().WhereEq("app_id", id).First(ctx)
	if err != nil {
		return sockets.App{}, false
	}
	return toSocketsApp(app), true
}

func toSocketsApp(app models.SocketApp) sockets.App {
	return sockets.App{
		ID:                       app.AppID,
		Key:                      app.Key,
		Secret:                   app.Secret,
		Name:                     app.Name,
		AllowedOrigins:           app.AllowedOrigins.V,
		Enabled:                  app.Enabled,
		MaxConnections:           app.MaxConnections,
		MaxChannelsPerConnection: app.MaxChannelsPerConnection,
		MaxMessageSize:           app.MaxMessageSize,
		WebhookURL:               app.WebhookURL,
		WebhookEvents:            app.WebhookEvents.V,
	}
}
