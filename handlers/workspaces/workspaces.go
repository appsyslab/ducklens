package workspaces

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type CreateWorkspace struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (f *CreateWorkspace) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Description, rule.Max(500)),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[CreateWorkspace]()
	if err != nil {
		return web.Fail(err)
	}

	name := strings.TrimSpace(form.Name)
	exists, err := model.Query[models.Workspace]().
		Where("user_id", "=", user.ID).
		Where("name", "=", name).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if exists {
		return web.Invalid("name", "A workspace with this name already exists.")
	}

	ws := models.Workspace{
		UserID:      user.ID,
		Name:        name,
		Description: strings.TrimSpace(form.Description),
	}
	if err := model.Create(r, &ws); err != nil {
		return web.Fail(err)
	}

	return web.Created(ws)
}

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	count, err := model.Query[models.Workspace]().
		Where("user_id", "=", user.ID).
		Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count <= 1 {
		return web.JSON(map[string]any{"error": "Cannot delete your only workspace."}).WithStatus(http.StatusUnprocessableEntity)
	}

	if err := model.Delete(r, &ws); err != nil {
		return web.Fail(err)
	}
	_ = services.From(r).DuckDB.DeleteWorkspaceStorage(ws.ID)

	return web.JSON(map[string]any{"deleted": true})
}
