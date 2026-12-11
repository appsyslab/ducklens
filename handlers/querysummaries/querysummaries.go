package querysummaries

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type SummarizeSQLRequest struct {
	WorkspaceID   *int64                  `json:"workspace_id"`
	SQL           string                  `json:"sql"`
	Params        []duckengine.QueryParam `json:"params"`
	SamplePercent int                     `json:"sample_percent"`
}

func (f *SummarizeSQLRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SQL, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[SummarizeSQLRequest]()
	if err != nil {
		return web.Fail(err)
	}

	if form.SamplePercent <= 0 || form.SamplePercent > 100 {
		form.SamplePercent = 100
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if form.WorkspaceID != nil {
		sc.WorkspaceID = actions.ResolveOwnedWorkspaceID(r, user.ID, *form.WorkspaceID)
	}

	resolvedSQL, err := duckengine.SubstituteSQLParams(form.SQL, form.Params)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	result, err := services.From(r).DuckDB.SummarizeSQL(r, resolvedSQL, sc, form.SamplePercent)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(result)
}
