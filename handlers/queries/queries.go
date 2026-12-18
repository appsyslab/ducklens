package queries

import (
	"net/http"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type ExecuteQuery struct {
	WorkspaceID *int64                  `json:"workspace_id"`
	QueryID     string                  `json:"query_id"`
	SQL         string                  `json:"sql"`
	Params      []duckengine.QueryParam `json:"params"`
	MaxRows     int                     `json:"max_rows"`
	Profile     bool                    `json:"profile"`
}

func (f *ExecuteQuery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SQL, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[ExecuteQuery]()
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if form.WorkspaceID != nil {
		sc.WorkspaceID = actions.ResolveOwnedWorkspaceID(r, user.ID, *form.WorkspaceID)
	}

	sqlText := strings.TrimSpace(form.SQL)
	resolvedSQL, paramErr := duckengine.SubstituteSQLParams(sqlText, form.Params)
	if paramErr != nil {
		return web.JSON(map[string]any{
			"error": paramErr.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	result, execErr := services.From(r).DuckDB.ExecuteSQLWithOptions(r, resolvedSQL, sc, duckengine.ExecuteSQLOptions{
		QueryID: form.QueryID,
		MaxRows: form.MaxRows,
		Profile: form.Profile,
	})

	var validatedWorkspaceID *int64
	if sc.WorkspaceID > 0 {
		wsID := sc.WorkspaceID
		validatedWorkspaceID = &wsID
	}

	entry := models.QueryHistory{
		UserID:      user.ID,
		WorkspaceID: validatedWorkspaceID,
		SQL:         resolvedSQL,
		Status:      "ok",
	}
	if execErr != nil {
		entry.Status = "error"
		entry.ErrorMessage = execErr.Error()
		_ = model.Create(r, &entry)
		return web.JSON(map[string]any{
			"error":   execErr.Error(),
			"history": entry,
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	entry.RowCount = int64(result.RowCount)
	entry.DurationMs = result.DurationMs
	_ = model.Create(r, &entry)

	return web.JSON(map[string]any{
		"result":  result,
		"history": entry,
	})
}
