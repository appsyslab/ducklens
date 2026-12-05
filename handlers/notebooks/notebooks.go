package notebooks

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
)

type UpsertNotebook struct {
	Name      string `json:"name"`
	CellsJSON string `json:"cells_json"`
}

func (f *UpsertNotebook) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(140)),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpsertNotebook]()
	if err != nil {
		return web.Fail(err)
	}

	cells := strings.TrimSpace(form.CellsJSON)
	if cells == "" {
		cells = "[]"
	}

	nb := models.Notebook{
		UserID:      user.ID,
		WorkspaceID: ws.ID,
		Name:        strings.TrimSpace(form.Name),
		CellsJSON:   cells,
	}
	if err := model.Create(r, &nb); err != nil {
		return web.Fail(err)
	}

	return web.Created(nb)
}

func Update(r *web.Request) *web.Response {
	nb, err := model.FromRoute[models.Notebook](r, "notebook")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpdateNotebook(&nb)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpsertNotebook]()
	if err != nil {
		return web.Fail(err)
	}

	nb.Name = strings.TrimSpace(form.Name)
	if strings.TrimSpace(form.CellsJSON) != "" {
		nb.CellsJSON = form.CellsJSON
	}

	if err := model.Save(r, &nb); err != nil {
		return web.Fail(err)
	}

	return web.JSON(nb)
}

func Destroy(r *web.Request) *web.Response {
	nb, err := model.FromRoute[models.Notebook](r, "notebook")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteNotebook(&nb)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &nb); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
