package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

// The sampler writes one row per tick with live hub state, and prunes
// samples past the retention window in the same tick.
func TestMetricsSamplerWritesAndPrunes(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	svc := services.From(ctx)

	app := models.NewSocketApp("Chat", []string{"*"})
	if err := model.Create(ctx, &app); err != nil {
		t.Fatal(err)
	}
	// Real hub traffic so counters are non-zero: one delivered message.
	svc.Hub.Publish(app.AppID, "public-news", "headline", []byte(`"hi"`), "", "rest")

	now := time.Now().UTC().Truncate(time.Second)
	old := models.MetricSample{SampledAt: now.Add(-40 * 24 * time.Hour), Connections: 99}
	recent := models.MetricSample{SampledAt: now.Add(-time.Hour), Connections: 3}
	for _, sample := range []*models.MetricSample{&old, &recent} {
		if err := model.Create(ctx, sample); err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.MetricsTick(ctx, now); err != nil {
		t.Fatal(err)
	}

	samples, err := model.Query[models.MetricSample]().OrderBy("sampled_at").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("samples after tick = %d, want 2 (recent + new, old pruned): %+v", len(samples), samples)
	}
	latest := samples[1]
	if !latest.SampledAt.Equal(now) {
		t.Fatalf("latest sampled_at = %v, want %v", latest.SampledAt, now)
	}
	if latest.Apps != 1 {
		t.Fatalf("apps gauge = %d, want 1", latest.Apps)
	}
	if latest.MessagesIn < 0 || latest.Connections != 0 || latest.Channels != 0 {
		t.Fatalf("unexpected gauges: %+v", latest)
	}
}

// Downsampling averages gauges per bucket, converts cumulative
// counters to per-second rates, and treats a counter decrease as a
// node-restart reset instead of negative traffic.
func TestDownsampleSamples(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	rng := services.HistoryRange{Key: "1h", Window: time.Hour, Bucket: 10 * time.Minute}
	at := func(minutesAgo int) time.Time { return now.Add(-time.Duration(minutesAgo) * time.Minute) }
	samples := []models.MetricSample{
		// Pre-window baseline bucket.
		{SampledAt: at(65), Connections: 10, MessagesIn: 100, WebhookFailed: 2},
		// First in-window bucket: two samples averaged.
		{SampledAt: at(55), Connections: 20, Channels: 4, MessagesIn: 160, WebhookFailed: 2},
		{SampledAt: at(51), Connections: 40, Channels: 6, MessagesIn: 220, WebhookFailed: 5},
		// Second bucket after a restart: counter reset 220 -> 30.
		{SampledAt: at(41), Connections: 5, Channels: 1, MessagesIn: 30, WebhookFailed: 0},
	}
	points := services.DownsampleSamples(samples, rng, now)
	if len(points) != 2 {
		t.Fatalf("points = %d, want 2: %+v", len(points), points)
	}
	if points[0].Connections != 30 || points[0].Channels != 5 {
		t.Fatalf("gauge averages = %+v, want connections 30 channels 5", points[0])
	}
	// (220-100) over 14 minutes = 120/840 per second.
	if got, want := points[0].MessagesInRate, 120.0/840.0; got != want {
		t.Fatalf("messages_in_rate = %v, want %v", got, want)
	}
	// Reset: only the post-reset 30 counts, over 10 minutes.
	if got, want := points[1].MessagesInRate, 30.0/600.0; got != want {
		t.Fatalf("reset messages_in_rate = %v, want %v", got, want)
	}
	if points[1].WebhookFailedRate != 0 {
		t.Fatalf("webhook_failed_rate after reset = %v, want 0", points[1].WebhookFailedRate)
	}
	if empty := services.DownsampleSamples(nil, rng, now); len(empty) != 0 {
		t.Fatalf("empty downsample = %+v", empty)
	}
}

// The Metrics page renders for viewers (read-only) with a valid range,
// and an unknown range falls back instead of erroring.
func TestMetricsPageForViewer(t *testing.T) {
	client := tests.New(t)
	viewer := client.Create(factories.User.State(factories.Viewer))

	client.ActingAs(&viewer).Get("/metrics/history").AssertOK().AssertInertia("Metrics/Index")
	client.ActingAs(&viewer).Get("/metrics/history?range=7d").AssertOK()
	client.ActingAs(&viewer).Get("/metrics/history?range=bogus").AssertOK()
	client.Get("/metrics/history").AssertRedirectToRoute("login")
}
