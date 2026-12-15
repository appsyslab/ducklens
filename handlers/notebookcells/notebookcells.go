package notebookcells

import (
	"fmt"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type RunCellRequest struct {
	WorkspaceID int64            `json:"workspace_id"`
	Type        string           `json:"type"`
	Source      string           `json:"source"`
	LastSQLRows []map[string]any `json:"last_sql_rows"`
}

func (f *RunCellRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.In("sql", "python")),
		rule.Field(&f.Source, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[RunCellRequest]()
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	sc.WorkspaceID = actions.ResolveOwnedWorkspaceID(r, user.ID, form.WorkspaceID)

	if form.Type == "sql" {
		res, execErr := services.From(r).DuckDB.ExecuteSQL(r, form.Source, sc, 500)
		if execErr != nil {
			return web.JSON(map[string]any{
				"kind":  "error",
				"error": execErr.Error(),
			}).WithStatus(http.StatusUnprocessableEntity)
		}

		return web.JSON(map[string]any{
			"kind":        "table",
			"result":      res,
			"duration_ms": res.DurationMs,
		})
	}

	if !services.From(r).PyKernel.Enabled() {
		return web.JSON(map[string]any{
			"kind":  "error",
			"error": "Python kernel execution is disabled by server policy (DUCKLENS_MODE / DUCKLENS_ENABLE_PYTHON).",
		}).WithStatus(http.StatusForbidden)
	}

	sourceMap := make(map[string]string, len(sc.Sources))
	for _, s := range sc.Sources {
		sourceMap[s.Name] = s.Path
	}

	kernelKey := fmt.Sprintf("u%d_w%d", user.ID, form.WorkspaceID)
	out, execErr := services.From(r).PyKernel.Execute(r, kernelKey, form.Source, sourceMap, form.LastSQLRows)
	if execErr != nil {
		return web.JSON(map[string]any{
			"kind":  "error",
			"error": execErr.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{
		"kind":        "text",
		"stdout":      out.Stdout,
		"stderr":      out.Stderr,
		"exit_code":   out.ExitCode,
		"duration_ms": out.DurationMs,
	})
}
