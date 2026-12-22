package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

// Role is a dashboard user's access level. Admins manage everything;
// viewers are read-only (see handlers/guard).
type Role string

const (
	RoleAdmin  Role = "admin"
	RoleViewer Role = "viewer"
)

func (r Role) Valid() bool { return r == RoleAdmin || r == RoleViewer }

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	// Role defaults to admin in the database so users that existed
	// before RBAC (and the seeded admin) keep full access; the
	// db:",default" tag leaves an empty role out of inserts so the
	// database default applies.
	Role          Role      `json:"role" db:",default"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// IsAdmin reports whether the user may mutate dashboard state. Only an
// explicit admin role counts: an empty or unknown role is read-only.
func (u *User) IsAdmin() bool {
	return u != nil && u.Role == RoleAdmin
}

// AdminOnly is the reusable ability behind every mutating dashboard
// action (apps, connections, webhooks, debug publish, user management,
// and future alert rules). The route guard in handlers/guard enforces
// it for whole route groups; handlers may also check it directly with
// auth.Authorize.
func AdminOnly() auth.Ability[User] {
	return func(_ context.Context, user *User) error {
		if user.IsAdmin() {
			return nil
		}
		return auth.Deny("Forbidden: this action requires the admin role. Viewers have read-only access.")
	}
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
