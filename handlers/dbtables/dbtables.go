package dbtables

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/duckengine"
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

func loadAttachedDBSource(r *web.Request) (duckengine.SourceSpec, *web.Response) {
	src, err := model.FromRoute[models.DataSource](r, "source")
	if err != nil {
		return duckengine.SourceSpec{}, web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewDataSource(&src)); err != nil {
		return duckengine.SourceSpec{}, web.Fail(err)
	}
	if !duckengine.IsAttachedDBFormat(src.Format) {
		return duckengine.SourceSpec{}, web.JSON(map[string]any{
			"error": "This data source is not an attached DuckDB or SQLite database.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	if src.SourceType != "local" || !services.From(r).Security.IsLocalPathAllowed(src.Path) {
		return duckengine.SourceSpec{}, web.JSON(map[string]any{
			"error": "This local database path is outside the allowed directories configured in DUCKLENS_ALLOWED_DIRS.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return duckengine.SourceSpec{
		Name:       src.Name,
		Path:       src.Path,
		SourceType: src.SourceType,
		Format:     src.Format,
		Options:    duckengine.ParseOptions(src.OptionsJSON),
	}, nil
}

func Index(r *web.Request) *web.Response {
	spec, errResp := loadAttachedDBSource(r)
	if errResp != nil {
		return errResp
	}

	tables, err := services.From(r).DuckDB.ListAttachedDBTables(r, spec)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{"tables": tables})
}

func Sample(r *web.Request) *web.Response {
	spec, errResp := loadAttachedDBSource(r)
	if errResp != nil {
		return errResp
	}

	params, _ := r.Query[SampleParams]()
	if strings.TrimSpace(params.Table) == "" {
		return web.JSON(map[string]any{"error": "table name is required"}).WithStatus(http.StatusUnprocessableEntity)
	}
	if params.Limit <= 0 {
		params.Limit = 100
	}

	res, err := services.From(r).DuckDB.SampleAttachedDBTable(r, spec, params.Schema, params.Table, params.Limit, params.Offset)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(res)
}

func Summarize(r *web.Request) *web.Response {
	spec, errResp := loadAttachedDBSource(r)
	if errResp != nil {
		return errResp
	}

	form, err := r.Validate[SummarizeRequest]()
	if err != nil {
		return web.Fail(err)
	}
	if form.SamplePercent <= 0 || form.SamplePercent > 100 {
		form.SamplePercent = 100
	}

	res, err := services.From(r).DuckDB.SummarizeAttachedDBTable(r, spec, form.Schema, form.Table, form.SamplePercent)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(res)
}
