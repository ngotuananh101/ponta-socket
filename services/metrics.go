package services

import (
	"context"
	"log"
	"time"

	"go.laravel.com/model"

	"app/models"
)

// Historical metrics: a sampler goroutine in this process periodically
// snapshots whole-server state into metric_samples (see
// models.MetricSample for gauge vs cumulative-counter semantics) and
// prunes rows past the retention window. With Redis scaling the tick
// runs under a cluster lock, so exactly one node writes each sample;
// single-node always
// writes. A failed tick (DB or Redis down) is logged and skipped —
// the sampler must never crash or block the socket paths.
//
// Configuration (env):
//   METRICS_SAMPLE_INTERVAL_SECONDS  default 60; 0 disables sampling
//                                    and alert evaluation entirely.
//   METRICS_RETENTION_DAYS           default 30; minimum 1.

// MetricPoint is one downsampled bucket of the history series sent to
// the Metrics page. Gauges are bucket averages; message/webhook fields
// are per-second rates derived from the cumulative counters (reset
// aware), so charts stay comparable across ranges and restarts.
type MetricPoint struct {
	Time              time.Time `json:"time"`
	Connections       float64   `json:"connections"`
	Channels          float64   `json:"channels"`
	Apps              float64   `json:"apps"`
	MessagesInRate    float64   `json:"messages_in_rate"`
	MessagesOutRate   float64   `json:"messages_out_rate"`
	WebhookFailedRate float64   `json:"webhook_failed_rate"`
}

// HistoryRange is one selectable chart window. Bucket is the
// downsampling width: raw samples are averaged (gauges) or
// rate-converted (counters) into at most ~120 points per chart.
type HistoryRange struct {
	Key    string
	Window time.Duration
	Bucket time.Duration
}

var HistoryRanges = []HistoryRange{
	{Key: "1h", Window: time.Hour, Bucket: 30 * time.Second},
	{Key: "24h", Window: 24 * time.Hour, Bucket: 15 * time.Minute},
	{Key: "7d", Window: 7 * 24 * time.Hour, Bucket: time.Hour},
	{Key: "30d", Window: 30 * 24 * time.Hour, Bucket: 6 * time.Hour},
}

// ParseHistoryRange resolves a range key, defaulting to 24h.
func ParseHistoryRange(key string) HistoryRange {
	for _, r := range HistoryRanges {
		if r.Key == key {
			return r
		}
	}
	return HistoryRanges[1]
}

// startMetricsSampler launches the periodic tick. It is not started
// under APP_ENV=testing (tests call MetricsTick directly) nor when the
// interval is 0. The first tick waits one interval (capped at 15s so
// short-interval setups and fresh deploys show data quickly), which
// also keeps short-lived CLI processes (migrate, seed) from sampling
// before their own work is done.
func (s *Services) startMetricsSampler(ctx context.Context) {
	if s.MetricsInterval <= 0 {
		log.Printf("metrics: sampler disabled (METRICS_SAMPLE_INTERVAL_SECONDS=0)")
		return
	}
	go func() {
		first := s.MetricsInterval
		if first > 15*time.Second {
			first = 15 * time.Second
		}
		timer := time.NewTimer(first)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.metricsTickLogged(ctx)
		ticker := time.NewTicker(s.MetricsInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.metricsTickLogged(ctx)
			}
		}
	}()
}

func (s *Services) metricsTickLogged(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("metrics: sampler tick panicked, continuing: %v", recovered)
		}
	}()
	if err := s.MetricsTick(ctx, time.Now().UTC()); err != nil {
		log.Printf("metrics: sampler tick failed, will retry next interval: %v", err)
	}
}

// MetricsTick is one sampler pass: take the cluster lock (multi-node),
// write one sample, prune past retention, then evaluate alert rules
// against the fresh data (same lock, so no duplicate alert webhooks
// across nodes). It returns an error only for the sample write
// itself; prune/alert failures are logged inside so they cannot stop
// sampling. Exported for tests.
func (s *Services) MetricsTick(ctx context.Context, now time.Time) error {
	ttl := 3 * s.MetricsInterval
	if ttl < 30*time.Second {
		ttl = 30 * time.Second
	}
	lock, ok := s.Hub.TryClusterLock("metrics-sampler", ttl)
	if !ok {
		return nil // another node owns this tick, or Redis is down
	}
	defer lock.Release()

	sample, err := s.snapshot(ctx, now)
	if err != nil {
		return err
	}
	if err := model.Create(ctx, &sample); err != nil {
		return err
	}
	if err := s.pruneMetricSamples(ctx, now); err != nil {
		log.Printf("metrics: retention prune failed: %v", err)
	}
	s.evaluateAlerts(ctx, now)
	return nil
}

// snapshot reads live hub state (cluster-wide when Redis is on: the
// hub aggregates registry/node counters) plus the stored app count.
func (s *Services) snapshot(ctx context.Context, now time.Time) (models.MetricSample, error) {
	apps, err := model.Query[models.SocketApp]().Count(ctx)
	if err != nil {
		return models.MetricSample{}, err
	}
	in, out := s.Hub.Totals()
	whOK, whFail := s.Hub.WebhookTotals()
	return models.MetricSample{
		SampledAt:      now,
		Connections:    int64(s.Hub.ConnectionCount()),
		Channels:       int64(len(s.Hub.Channels("", ""))),
		Apps:           int64(apps),
		MessagesIn:     in,
		MessagesOut:    out,
		WebhookSuccess: whOK,
		WebhookFailed:  whFail,
	}, nil
}

// pruneMetricSamples deletes samples and alert events older than the
// retention window.
func (s *Services) pruneMetricSamples(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-s.MetricsRetention)
	if _, err := model.Query[models.MetricSample]().
		WhereLt("sampled_at", cutoff).Delete(ctx); err != nil {
		return err
	}
	_, err := model.Query[models.AlertEvent]().
		WhereLt("created_at", cutoff).Delete(ctx)
	return err
}

// MetricHistory returns the downsampled series for a range ending at
// now, oldest first. Empty buckets are omitted (the chart connects
// across gaps); no samples at all returns an empty slice.
func (s *Services) MetricHistory(ctx context.Context, rng HistoryRange, now time.Time) ([]MetricPoint, error) {
	// Fetch one bucket of lookback before the window so the first
	// in-window bucket still has a counter baseline for its rate.
	from := now.Add(-rng.Window - rng.Bucket)
	samples, err := model.Query[models.MetricSample]().
		WhereGe("sampled_at", from).
		OrderBy("sampled_at").OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	return DownsampleSamples(samples, rng, now), nil
}

// DownsampleSamples buckets raw samples for charting. Gauges average
// within the bucket. Counter rates use the last sample of each bucket
// against the last sample of the previous non-empty bucket, divided
// by the actual elapsed seconds; a counter decrease (node restart)
// counts only the post-reset value. The first bucket's rate is 0
// unless a pre-window baseline sample exists. Exported for tests.
func DownsampleSamples(samples []models.MetricSample, rng HistoryRange, now time.Time) []MetricPoint {
	windowStart := now.Add(-rng.Window)
	type bucket struct {
		start time.Time
		count int
		conn  float64
		chan_ float64
		apps  float64
		last  models.MetricSample
	}
	var buckets []*bucket
	byStart := map[int64]*bucket{}
	for _, sample := range samples {
		start := sample.SampledAt.Truncate(rng.Bucket)
		b, ok := byStart[start.Unix()]
		if !ok {
			b = &bucket{start: start}
			byStart[start.Unix()] = b
			buckets = append(buckets, b)
		}
		b.count++
		b.conn += float64(sample.Connections)
		b.chan_ += float64(sample.Channels)
		b.apps += float64(sample.Apps)
		b.last = sample
	}

	points := []MetricPoint{}
	var prev *models.MetricSample
	for _, b := range buckets {
		if !b.start.Add(rng.Bucket).After(windowStart) {
			// Pre-window bucket: baseline for the first rate only.
			last := b.last
			prev = &last
			continue
		}
		point := MetricPoint{
			Time:        b.start,
			Connections: b.conn / float64(b.count),
			Channels:    b.chan_ / float64(b.count),
			Apps:        b.apps / float64(b.count),
		}
		if prev != nil {
			elapsed := b.last.SampledAt.Sub(prev.SampledAt).Seconds()
			if elapsed > 0 {
				point.MessagesInRate = counterRate(prev.MessagesIn, b.last.MessagesIn, elapsed)
				point.MessagesOutRate = counterRate(prev.MessagesOut, b.last.MessagesOut, elapsed)
				point.WebhookFailedRate = counterRate(prev.WebhookFailed, b.last.WebhookFailed, elapsed)
			}
		}
		points = append(points, point)
		last := b.last
		prev = &last
	}
	return points
}

// counterRate converts two cumulative counter readings into a
// per-second rate, treating a decrease as a reset to zero.
func counterRate(before, after int64, elapsedSeconds float64) float64 {
	delta := after - before
	if delta < 0 {
		delta = after
	}
	if delta < 0 {
		delta = 0
	}
	return float64(delta) / elapsedSeconds
}
