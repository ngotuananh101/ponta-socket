package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// AppStat is one row of the overview / apps tables.
type AppStat struct {
	models.SocketApp
	Connections int   `json:"connections"`
	Channels    int   `json:"channels"`
	MessagesIn  int64 `json:"messages_in"`
	MessagesOut int64 `json:"messages_out"`
}

// AppStats joins stored apps with live hub counters.
func AppStats(r *web.Request) ([]AppStat, error) {
	apps, err := model.Query[models.SocketApp]().OrderBy("created_at").Get(r)
	if err != nil {
		return nil, err
	}
	hub := services.From(r).Hub
	stats := make([]AppStat, 0, len(apps))
	for _, app := range apps {
		in, out := hub.Counters(app.AppID)
		stats = append(stats, AppStat{
			SocketApp:   app,
			Connections: hub.AppConnectionCount(app.AppID),
			Channels:    len(hub.Channels(app.AppID, "")),
			MessagesIn:  in,
			MessagesOut: out,
		})
	}
	return stats, nil
}

func Index(r *web.Request) *web.Response {
	stats, err := AppStats(r)
	if err != nil {
		return web.Fail(err)
	}
	hub := services.From(r).Hub
	in, out := hub.Totals()
	return inertia.Render("Dashboard", inertia.Props{
		"overview": map[string]any{
			"apps":         len(stats),
			"connections":  hub.ConnectionCount(),
			"channels":     len(hub.Channels("", "")),
			"messages_in":  in,
			"messages_out": out,
			"uptime_sec":   int(hub.Uptime().Seconds()),
		},
		"apps": stats,
	})
}
