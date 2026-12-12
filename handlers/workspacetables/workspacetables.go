package workspacetables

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

type SampleParams struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type SummarizeRequest struct {
	Schema        string `json:"schema"`
	Table         string `json:"table"`
	SamplePercent int    `json:"sample_percent"`
}

func (f *SummarizeRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Table, rule.Required),
	)
}

type DropRequest struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Type   string `json:"type"`
}

func (f *DropRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Table, rule.Required),
	)
}

func Index(r *web.Request) *web.Response {
	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	eng := services.From(r).DuckDB
	tables, err := eng.ListWorkspaceTables(r, ws.ID)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{
		"tables":       tables,
		"storage_mode": eng.StorageMode(),
	})
}

func Sample(r *web.Request) *web.Response {
	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	params, _ := r.Query[SampleParams]()
	if strings.TrimSpace(params.Table) == "" {
		return web.JSON(map[string]any{"error": "table name is required"}).WithStatus(http.StatusUnprocessableEntity)
	}
	if params.Limit <= 0 {
		params.Limit = 100
	}

	res, err := services.From(r).DuckDB.SampleWorkspaceTable(r, ws.ID, params.Schema, params.Table, params.Limit, params.Offset)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(res)
}

func Summarize(r *web.Request) *web.Response {
	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[SummarizeRequest]()
	if err != nil {
		return web.Fail(err)
	}
	if form.SamplePercent <= 0 || form.SamplePercent > 100 {
		form.SamplePercent = 100
	}

	res, err := services.From(r).DuckDB.SummarizeWorkspaceTable(r, ws.ID, form.Schema, form.Table, form.SamplePercent)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(res)
}

func Destroy(r *web.Request) *web.Response {
	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	var req DropRequest
	if q, qErr := r.Query[DropRequest](); qErr == nil && strings.TrimSpace(q.Table) != "" {
		req = q
	} else {
		form, err := r.Validate[DropRequest]()
		if err != nil {
			return web.Fail(err)
		}
		req = form
	}

	if err := services.From(r).DuckDB.DropWorkspaceTable(r, ws.ID, req.Schema, req.Table, req.Type); err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{"dropped": true})
}
