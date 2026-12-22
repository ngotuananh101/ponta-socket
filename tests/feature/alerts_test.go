package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

// alertReceiver records webhook bodies and signature headers.
type alertReceiver struct {
	mu         sync.Mutex
	bodies     [][]byte
	signatures []string
}

func (r *alertReceiver) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.bodies = append(r.bodies, body)
		r.signatures = append(r.signatures, req.Header.Get("X-Ponta-Signature"))
		r.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}
}

func (r *alertReceiver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.bodies)
}

func (r *alertReceiver) payload(t *testing.T, i int) map[string]any {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	var payload map[string]any
	if err := json.Unmarshal(r.bodies[i], &payload); err != nil {
		t.Fatalf("payload %d not JSON: %v (%s)", i, err, r.bodies[i])
	}
	return payload
}

// A rule fires exactly once while breaching, resolves once when the
// condition clears, is suppressed inside its cooldown, and fires
// again after the cooldown. Payloads are HMAC-signed with the rule
// secret and every transition lands in alert_events.
func TestAlertFireResolveCooldown(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	svc := services.From(ctx)
	receiver := &alertReceiver{}
	server := httptest.NewServer(receiver.handler())
	defer server.Close()
	svc.AlertHTTPClient = server.Client()

	rule := models.AlertRule{
		Name: "Any connections", Metric: models.AlertMetricConnections,
		Operator: models.AlertOpGTE, Threshold: 0, // always breaching
		WindowSeconds: 0, CooldownSeconds: 600,
		WebhookURL: server.URL, Secret: "s3cret", Enabled: true,
		State: models.AlertStateOK,
	}
	if err := model.Create(ctx, &rule); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	tick := func(at time.Time) {
		t.Helper()
		if err := svc.MetricsTick(ctx, at); err != nil {
			t.Fatal(err)
		}
	}

	// Fire once; a second breaching tick sends nothing more.
	tick(now)
	tick(now.Add(time.Minute))
	if got := receiver.count(); got != 1 {
		t.Fatalf("webhooks after two breaching ticks = %d, want 1", got)
	}
	payload := receiver.payload(t, 0)
	if payload["status"] != "firing" || payload["rule"] != "Any connections" ||
		payload["metric"] != "connections" || payload["operator"] != "gte" {
		t.Fatalf("firing payload = %v", payload)
	}
	// Signature verifies against the raw body with the rule secret.
	mac := hmac.New(sha256.New, []byte("s3cret"))
	receiver.mu.Lock()
	mac.Write(receiver.bodies[0])
	wantSig := hex.EncodeToString(mac.Sum(nil))
	gotSig := receiver.signatures[0]
	receiver.mu.Unlock()
	if gotSig != wantSig {
		t.Fatalf("signature = %q, want %q", gotSig, wantSig)
	}
	client.Refresh(&rule)
	if rule.State != models.AlertStateFiring || rule.LastFiredAt == nil {
		t.Fatalf("rule after fire = %+v", rule)
	}

	// Raise the threshold so the condition clears: one resolved.
	if err := model.Update(ctx, &rule, db.Values{"threshold": 1000.0}); err != nil {
		t.Fatal(err)
	}
	tick(now.Add(2 * time.Minute))
	if got := receiver.count(); got != 2 {
		t.Fatalf("webhooks after resolve = %d, want 2", got)
	}
	if payload := receiver.payload(t, 1); payload["status"] != "resolved" {
		t.Fatalf("second payload = %v, want resolved", payload)
	}

	// Breach again inside the 600s cooldown: suppressed.
	if err := model.Update(ctx, &rule, db.Values{"threshold": 0.0}); err != nil {
		t.Fatal(err)
	}
	tick(now.Add(3 * time.Minute))
	if got := receiver.count(); got != 2 {
		t.Fatalf("webhooks inside cooldown = %d, want 2 (suppressed)", got)
	}
	client.Refresh(&rule)
	if rule.State != models.AlertStateOK {
		t.Fatalf("rule state inside cooldown = %s, want ok", rule.State)
	}

	// After the cooldown the still-breaching rule fires again.
	tick(now.Add(11 * time.Minute))
	if got := receiver.count(); got != 3 {
		t.Fatalf("webhooks after cooldown = %d, want 3", got)
	}
	if payload := receiver.payload(t, 2); payload["status"] != "firing" {
		t.Fatalf("third payload = %v, want firing", payload)
	}

	events, err := model.Query[models.AlertEvent]().OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("alert events = %d, want 3", len(events))
	}
	for i, want := range []string{"firing", "resolved", "firing"} {
		if events[i].Status != want || events[i].Delivery != "success" || events[i].HTTPStatus != 200 {
			t.Fatalf("event %d = %+v, want %s success 200", i, events[i], want)
		}
	}
}

// Sustained-gauge and rate rules read stored samples: a gauge rule
// with a window needs the whole window breaching, and a webhook
// failure count uses counter growth over the window.
func TestAlertWindowSemantics(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	svc := services.From(ctx)
	receiver := &alertReceiver{}
	server := httptest.NewServer(receiver.handler())
	defer server.Close()
	svc.AlertHTTPClient = server.Client()

	now := time.Now().UTC().Truncate(time.Second)
	// Samples: connections 50 five minutes ago, failures grow 0 -> 3.
	for _, sample := range []models.MetricSample{
		{SampledAt: now.Add(-5 * time.Minute), Connections: 50, WebhookFailed: 0},
		{SampledAt: now.Add(-time.Minute), Connections: 50, WebhookFailed: 3},
	} {
		sample := sample
		if err := model.Create(ctx, &sample); err != nil {
			t.Fatal(err)
		}
	}
	rules := []models.AlertRule{
		{ // sustained: window covered, all samples breach -> fires
			Name: "Sustained", Metric: models.AlertMetricConnections,
			Operator: models.AlertOpGT, Threshold: 10, WindowSeconds: 300,
			WebhookURL: server.URL, Enabled: true, State: models.AlertStateOK,
		},
		{ // window longer than history -> cannot fire yet
			Name: "TooLong", Metric: models.AlertMetricConnections,
			Operator: models.AlertOpGT, Threshold: 10, WindowSeconds: 3600,
			WebhookURL: server.URL, Enabled: true, State: models.AlertStateOK,
		},
		{ // 3 failures in the window >= 3 -> fires
			Name: "Failures", Metric: models.AlertMetricWebhookFailures,
			Operator: models.AlertOpGTE, Threshold: 3, WindowSeconds: 300,
			WebhookURL: server.URL, Enabled: true, State: models.AlertStateOK,
		},
	}
	for i := range rules {
		if err := model.Create(ctx, &rules[i]); err != nil {
			t.Fatal(err)
		}
	}
	// Three real failed deliveries so the fresh sample's cumulative
	// counter matches the stored history (3), instead of resetting.
	for range 3 {
		svc.Hub.RecordWebhookResult("app", false)
	}
	// The tick writes a fresh sample with 0 live connections, inside
	// the sustained rule's window and below its threshold.
	if err := svc.MetricsTick(ctx, now); err != nil {
		t.Fatal(err)
	}
	fired := map[string]bool{}
	for i := 0; i < receiver.count(); i++ {
		fired[receiver.payload(t, i)["rule"].(string)] = true
	}
	if fired["Sustained"] {
		t.Fatal("sustained rule fired although the fresh sample is below threshold")
	}
	if fired["TooLong"] {
		t.Fatal("rule fired without enough history to cover its window")
	}
	if !fired["Failures"] {
		t.Fatal("webhook_failures rule did not fire on 3 failures in window")
	}
}

func alertForm(name, webhookURL string) url.Values {
	return url.Values{
		"name": {name}, "metric": {"connections"}, "operator": {"gt"},
		"threshold": {"100"}, "window_seconds": {"0"}, "cooldown_seconds": {"900"},
		"webhook_url": {webhookURL}, "enabled": {"true"},
	}
}

// Admins manage rules (audited, secret write-only); viewers can read
// the page but every mutation is 403.
func TestAlertRulesRBACAndCRUD(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User)
	viewer := client.Create(factories.User.State(factories.Viewer))

	client.ActingAs(&viewer).Get("/alerts").AssertOK().AssertInertia("Alerts/Index")
	client.ActingAs(&viewer).Post("/alerts", alertForm("Nope", "http://127.0.0.1:1/hook")).AssertForbidden()
	client.AssertDatabaseMissing("alert_rules", db.Values{"name": "Nope"})

	form := alertForm("High connections", "http://127.0.0.1:1/hook")
	form.Set("secret", "topsecret")
	client.ActingAs(&admin).Post("/alerts", form).AssertRedirectToRoute("alerts.index")
	rule, err := model.Query[models.AlertRule]().WhereEq("name", "High connections").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if rule.Secret != "topsecret" || !rule.Enabled || rule.State != models.AlertStateOK {
		t.Fatalf("created rule = %+v", rule)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": admin.ID, "action": "alert_rule.created",
	})

	// Viewer mutations on the existing rule are blocked too.
	id := itoa(rule.ID)
	client.ActingAs(&viewer).Put("/alerts/"+id, alertForm("Renamed", "http://127.0.0.1:1/hook")).AssertForbidden()
	client.ActingAs(&viewer).Post("/alerts/"+id+"/toggle", url.Values{}).AssertForbidden()
	client.ActingAs(&viewer).Delete("/alerts/" + id).AssertForbidden()
	client.Refresh(&rule)
	if rule.Name != "High connections" || !rule.Enabled {
		t.Fatalf("rule mutated by viewer: %+v", rule)
	}

	// Validation: bad metric, bad URL, negative threshold.
	bad := alertForm("Bad", "not-a-url")
	client.ActingAs(&admin).Post("/alerts", bad).AssertInvalid("webhook_url")
	bad = alertForm("Bad", "http://127.0.0.1:1/hook")
	bad.Set("metric", "cpu")
	client.ActingAs(&admin).Post("/alerts", bad).AssertInvalid("metric")
	bad = alertForm("Bad", "http://127.0.0.1:1/hook")
	bad.Set("threshold", "-5")
	client.ActingAs(&admin).Post("/alerts", bad).AssertInvalid("threshold")

	// Update without a secret keeps it; clear_secret removes it.
	update := alertForm("High connections v2", "http://127.0.0.1:2/hook")
	client.ActingAs(&admin).Put("/alerts/"+id, update).AssertRedirectToRoute("alerts.index")
	client.Refresh(&rule)
	if rule.Name != "High connections v2" || rule.Secret != "topsecret" {
		t.Fatalf("updated rule = %+v", rule)
	}
	update.Set("clear_secret", "true")
	client.ActingAs(&admin).Put("/alerts/"+id, update).AssertRedirectToRoute("alerts.index")
	client.Refresh(&rule)
	if rule.Secret != "" {
		t.Fatalf("secret not cleared: %q", rule.Secret)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": admin.ID, "action": "alert_rule.updated",
	})

	// Toggle pauses and resumes; delete removes the rule but keeps
	// its events (FK nulls).
	client.ActingAs(&admin).Post("/alerts/"+id+"/toggle", url.Values{}).AssertRedirectToRoute("alerts.index")
	client.Refresh(&rule)
	if rule.Enabled {
		t.Fatal("toggle did not pause the rule")
	}
	event := models.AlertEvent{
		AlertRuleID: &rule.ID, RuleName: rule.Name, Metric: rule.Metric,
		Status: "firing", Delivery: "success", HTTPStatus: 200, Attempts: 1,
	}
	if err := model.Create(client.Context(), &event); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).Delete("/alerts/" + id).AssertRedirectToRoute("alerts.index")
	client.AssertDatabaseMissing("alert_rules", db.Values{"id": rule.ID})
	client.Refresh(&event)
	if event.AlertRuleID != nil {
		t.Fatalf("event FK not nulled after rule delete: %+v", event)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": admin.ID, "action": "alert_rule.deleted",
	})
}
