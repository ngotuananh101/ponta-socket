// Package alerts serves the Alerts page: threshold rules over the
// historical metrics plus their firing/resolved event history.
// Viewers may read everything; every mutation route sits behind
// guard.RequireAdmin (see routes/web.go).
package alerts

import (
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/sockets"
)

// ruleRow is the safe shape sent to the page: the signing secret is
// replaced by whether one is set.
type ruleRow struct {
	models.AlertRule
	HasSecret bool `json:"has_secret"`
}

func Index(r *web.Request) *web.Response {
	rules, err := model.Query[models.AlertRule]().OrderBy("created_at").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]ruleRow, 0, len(rules))
	for _, rule := range rules {
		rows = append(rows, ruleRow{AlertRule: rule, HasSecret: rule.Secret != ""})
	}
	events, err := model.Query[models.AlertEvent]().OrderByDesc("id").Limit(100).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Alerts/Index", inertia.Props{
		"rules":  rows,
		"events": events,
	})
}

type RuleForm struct {
	Name            string  `json:"name"`
	Metric          string  `json:"metric"`
	Operator        string  `json:"operator"`
	Threshold       float64 `json:"threshold"`
	WindowSeconds   int64   `json:"window_seconds"`
	CooldownSeconds int64   `json:"cooldown_seconds"`
	WebhookURL      string  `json:"webhook_url"`
	// Secret is write-only: empty on update keeps the stored secret,
	// ClearSecret removes it.
	Secret      string `json:"secret"`
	ClearSecret bool   `json:"clear_secret"`
	Enabled     bool   `json:"enabled"`
}

func (f *RuleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Metric, rule.Required,
			rule.In(models.AlertMetricConnections, models.AlertMetricChannels,
				models.AlertMetricMessagesInRate, models.AlertMetricMessagesOutRate,
				models.AlertMetricWebhookFailures)),
		rule.Field(&f.Operator, rule.Required,
			rule.In(models.AlertOpGT, models.AlertOpGTE, models.AlertOpLT, models.AlertOpLTE)),
		rule.Field(&f.Threshold, rule.Min(0)),
		rule.Field(&f.WindowSeconds, rule.Min(0), rule.Max(86400)),
		rule.Field(&f.CooldownSeconds, rule.Min(0), rule.Max(604800)),
		rule.Field(&f.WebhookURL, rule.Required, rule.Max(2048)),
		rule.Field(&f.Secret, rule.Max(255)),
	)
}

// clean validates the webhook URL and normalizes the form. Rate and
// failure-count metrics need a window to measure over, so a zero
// window becomes 5 minutes for them.
func (f *RuleForm) clean() bool {
	f.Name = strings.TrimSpace(f.Name)
	f.WebhookURL = strings.TrimSpace(f.WebhookURL)
	if !sockets.ValidateWebhookURL(f.WebhookURL) {
		return false
	}
	if f.WindowSeconds == 0 && f.Metric != models.AlertMetricConnections &&
		f.Metric != models.AlertMetricChannels {
		f.WindowSeconds = 300
	}
	return true
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[RuleForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.clean() {
		return web.Invalid("webhook_url", "Webhook URL must be a valid http(s) URL.")
	}
	rule := models.AlertRule{
		Name:            form.Name,
		Metric:          form.Metric,
		Operator:        form.Operator,
		Threshold:       form.Threshold,
		WindowSeconds:   form.WindowSeconds,
		CooldownSeconds: form.CooldownSeconds,
		WebhookURL:      form.WebhookURL,
		Secret:          form.Secret,
		Enabled:         form.Enabled,
		State:           models.AlertStateOK,
	}
	if err := model.Create(r, &rule); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "alert_rule.created",
		fmt.Sprintf("%s (%s %s %g)", rule.Name, rule.Metric, rule.Operator, rule.Threshold))
	inertia.Flash(r, "status", "Alert rule "+rule.Name+" created.")
	return web.RedirectRoute("alerts.index")
}

func Update(r *web.Request) *web.Response {
	rule, err := model.FromRoute[models.AlertRule](r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[RuleForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.clean() {
		return web.Invalid("webhook_url", "Webhook URL must be a valid http(s) URL.")
	}
	values := db.Values{
		"name":             form.Name,
		"metric":           form.Metric,
		"operator":         form.Operator,
		"threshold":        form.Threshold,
		"window_seconds":   form.WindowSeconds,
		"cooldown_seconds": form.CooldownSeconds,
		"webhook_url":      form.WebhookURL,
		"enabled":          form.Enabled,
	}
	if form.ClearSecret {
		values["secret"] = ""
	} else if form.Secret != "" {
		values["secret"] = form.Secret
	}
	// Editing the condition or disabling resets a firing rule to ok
	// without a resolved webhook; the next breach fires fresh
	// (cooldown still applies from the last firing).
	if !form.Enabled || form.Metric != rule.Metric ||
		form.Operator != rule.Operator || form.Threshold != rule.Threshold {
		values["state"] = models.AlertStateOK
	}
	if err := model.Update(r, &rule, values); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "alert_rule.updated",
		fmt.Sprintf("%s (%s %s %g)", rule.Name, rule.Metric, rule.Operator, rule.Threshold))
	inertia.Flash(r, "status", "Alert rule "+rule.Name+" updated.")
	return web.RedirectRoute("alerts.index")
}

// Toggle flips enabled without touching the rest of the rule.
func Toggle(r *web.Request) *web.Response {
	rule, err := model.FromRoute[models.AlertRule](r)
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{"enabled": !rule.Enabled}
	if rule.Enabled {
		values["state"] = models.AlertStateOK
	}
	if err := model.Update(r, &rule, values); err != nil {
		return web.Fail(err)
	}
	action := "alert_rule.enabled"
	if !rule.Enabled {
		action = "alert_rule.disabled"
	}
	models.RecordAudit(r, action, rule.Name)
	return web.RedirectRoute("alerts.index")
}

func Destroy(r *web.Request) *web.Response {
	rule, err := model.FromRoute[models.AlertRule](r)
	if err != nil {
		return web.Fail(err)
	}
	name := rule.Name
	if err := model.Delete(r, &rule); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "alert_rule.deleted", name)
	inertia.Flash(r, "status", "Alert rule "+name+" deleted.")
	return web.RedirectRoute("alerts.index")
}
