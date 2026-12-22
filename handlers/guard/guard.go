// Package guard holds route middleware for dashboard authorization.
package guard

import (
	"net/http"

	"go.laravel.com/web"

	"app/models"
)

// RequireAdmin blocks every non-admin (viewer) request with a clear
// 403. Wrap each mutating route group with it — app create/update/
// delete/rotate-secret, connection disconnect, webhook retry, debug
// publish, user management, and future alert-rule mutations — so the
// backend enforces read-only viewers even if the UI is bypassed.
// Read routes stay outside the guard.
type RequireAdmin struct{}

func (RequireAdmin) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user.IsAdmin() {
		return next(r)
	}
	if user != nil {
		models.RecordAudit(r, "auth.denied", r.Method+" "+r.URL.Path)
	}
	return web.Abortf(http.StatusForbidden,
		"Forbidden: this action requires the admin role. Viewers have read-only access.")
}
