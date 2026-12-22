// Package users is the admin-only dashboard user management page:
// create users, change roles, reset passwords, delete users. All
// routes sit behind guard.RequireAdmin, so viewers never reach here.
package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// userRow is the safe shape sent to the page (never the password hash).
type userRow struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	Email     string      `json:"email"`
	Role      models.Role `json:"role"`
	CreatedAt time.Time   `json:"created_at"`
}

func Index(r *web.Request) *web.Response {
	all, err := model.Query[models.User]().OrderBy("created_at").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]userRow, 0, len(all))
	admins := 0
	for _, user := range all {
		if user.IsAdmin() {
			admins++
		}
		rows = append(rows, userRow{
			ID: user.ID, Name: user.Name, Email: user.Email,
			Role: user.Role, CreatedAt: user.CreatedAt,
		})
	}
	return inertia.Render("Users/Index", inertia.Props{
		"users":      rows,
		"adminCount": admins,
	})
}

type StoreForm struct {
	Name     string      `json:"name"`
	Email    string      `json:"email" transform:"lowercase"`
	Password string      `json:"password"`
	Role     models.Role `json:"role"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8)),
		rule.Field(&f.Role, rule.Required, rule.In(models.RoleAdmin, models.RoleViewer)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	user := models.User{Name: form.Name, Email: form.Email, Password: hashed, Role: form.Role}
	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "user.created", fmt.Sprintf("%s (%s)", user.Email, user.Role))
	inertia.Flash(r, "status", "User "+user.Email+" created.")
	return web.RedirectRoute("users.index")
}

type UpdateForm struct {
	Name string      `json:"name"`
	Role models.Role `json:"role"`
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Role, rule.Required, rule.In(models.RoleAdmin, models.RoleViewer)),
	)
}

// errLastAdmin stops a demotion/deletion that would leave the
// dashboard with no admin at all.
var errLastAdmin = errors.New("last admin")

const lastAdminMessage = "This is the last admin — promote another user to admin first."

// mutate runs fn inside a transaction after re-reading the target and
// the admin set under lock, so two admins cannot concurrently demote
// or delete each other into a zero-admin dashboard. fn receives the
// transaction context, the fresh target, and the current admin count;
// returning errLastAdmin aborts with a form error on field.
func mutate(r *web.Request, targetID int64, field string,
	fn func(ctx context.Context, target *models.User, adminCount int) error) *web.Response {
	err := db.Transaction(r, func(ctx context.Context) error {
		target, err := model.Query[models.User]().WhereEq("id", targetID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		admins, err := model.Query[models.User]().WhereEq("role", string(models.RoleAdmin)).LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}
		return fn(ctx, &target, len(admins))
	})
	if errors.Is(err, errLastAdmin) {
		return web.Invalid(field, lastAdminMessage)
	}
	if err != nil {
		return web.Fail(err)
	}
	return nil
}

func Update(r *web.Request) *web.Response {
	target, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[UpdateForm]()
	if err != nil {
		return web.Fail(err)
	}
	if resp := mutate(r, target.ID, "role", func(ctx context.Context, fresh *models.User, adminCount int) error {
		if fresh.IsAdmin() && form.Role != models.RoleAdmin && adminCount <= 1 {
			return errLastAdmin
		}
		oldRole := fresh.Role
		if err := model.Update(ctx, fresh, db.Values{"name": form.Name, "role": string(form.Role)}); err != nil {
			return err
		}
		if oldRole != form.Role {
			models.RecordAudit(ctx, "user.role_changed",
				fmt.Sprintf("%s (%s -> %s)", fresh.Email, oldRole, form.Role))
		} else {
			models.RecordAudit(ctx, "user.updated", fresh.Email)
		}
		return nil
	}); resp != nil {
		return resp
	}
	inertia.Flash(r, "status", "User "+target.Email+" updated.")
	return web.RedirectRoute("users.index")
}

type ResetPasswordForm struct {
	Password string `json:"password"`
}

func (f *ResetPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, rule.Min(8)),
	)
}

func ResetPassword(r *web.Request) *web.Response {
	target, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ResetPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &target, db.Values{"password": hashed}); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "user.password_reset", target.Email)
	inertia.Flash(r, "status", "Password reset for "+target.Email+".")
	return web.RedirectRoute("users.index")
}

func Destroy(r *web.Request) *web.Response {
	target, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	if resp := mutate(r, target.ID, "user", func(ctx context.Context, fresh *models.User, adminCount int) error {
		if fresh.IsAdmin() && adminCount <= 1 {
			return errLastAdmin
		}
		if err := model.Delete(ctx, fresh); err != nil {
			return err
		}
		models.RecordAudit(ctx, "user.deleted", fmt.Sprintf("%s (%s)", fresh.Email, fresh.Role))
		return nil
	}); resp != nil {
		return resp
	}
	inertia.Flash(r, "status", "User "+target.Email+" deleted.")
	return web.RedirectRoute("users.index")
}
