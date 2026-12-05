package queryexports

import (
	"bytes"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type ExportRequest struct {
	WorkspaceID *int64 `json:"workspace_id"`
	SQL         string `json:"sql"`
	Format      string `json:"format"`
}

func (f *ExportRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SQL, rule.Required),
		rule.Field(&f.Format, rule.Required, rule.In("csv", "json", "parquet")),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	form, err := r.Validate[ExportRequest]()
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

	if form.Format == "parquet" {
		data, err := services.From(r).DuckDB.ExportParquet(r, form.SQL, sc)
		if err != nil {
			return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
		}
		return web.Attachment("duckdb-export.parquet", bytes.NewReader(data))
	}

	if form.Format == "json" {
		data, err := services.From(r).DuckDB.ExportJSON(r, form.SQL, sc)
		if err != nil {
			return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
		}
		return web.Attachment("duckdb-export.json", bytes.NewReader(data))
	}

	data, err := services.From(r).DuckDB.ExportCSV(r, form.SQL, sc)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.Attachment("duckdb-export.csv", bytes.NewReader(data))
}
