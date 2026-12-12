package savedqueries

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

type CreateSavedQuery struct {
	Name               string `json:"name"`
	SQL                string `json:"sql"`
	ParamsJSON         string `json:"params_json"`
	ResultSnapshotJSON string `json:"result_snapshot_json"`
}

func (f *CreateSavedQuery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.SQL, rule.Required),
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

	form, err := r.Validate[CreateSavedQuery]()
	if err != nil {
		return web.Fail(err)
	}

	paramsJSON := strings.TrimSpace(form.ParamsJSON)
	if paramsJSON == "" {
		paramsJSON = "[]"
	}

	sq := models.SavedQuery{
		UserID:             user.ID,
		WorkspaceID:        ws.ID,
		Name:               strings.TrimSpace(form.Name),
		SQL:                strings.TrimSpace(form.SQL),
		ParamsJSON:         paramsJSON,
		ResultSnapshotJSON: form.ResultSnapshotJSON,
	}
	if err := model.Create(r, &sq); err != nil {
		return web.Fail(err)
	}

	return web.Created(sq)
}

func Destroy(r *web.Request) *web.Response {
	sq, err := model.FromRoute[models.SavedQuery](r, "savedQuery")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteSavedQuery(&sq)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &sq); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"deleted": true})
}
