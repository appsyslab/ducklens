package ucsummaries

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

type SummarizeUCRequest struct {
	Schema        string `json:"schema"`
	Table         string `json:"table"`
	SamplePercent int    `json:"sample_percent"`
}

func (f *SummarizeUCRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Schema, rule.Required),
		rule.Field(&f.Table, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	conn, err := model.FromRoute[models.UCConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessUCConnection(&conn)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[SummarizeUCRequest]()
	if err != nil {
		return web.Fail(err)
	}
	if form.SamplePercent <= 0 || form.SamplePercent > 100 {
		form.SamplePercent = 100
	}

	ucSpec, err := actions.DecryptUCConnection(r, conn)
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	res, err := services.From(r).DuckDB.SummarizeUCTable(r, ucSpec, form.Schema, form.Table, sc.Secrets, form.SamplePercent)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(res)
}
