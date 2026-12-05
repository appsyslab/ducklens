package ucsamples

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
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

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	conn, err := model.FromRoute[models.UCConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessUCConnection(&conn)); err != nil {
		return web.Fail(err)
	}

	params, _ := r.Query[SampleParams]()
	if params.Limit <= 0 {
		params.Limit = 100
	}

	ucSpec, err := actions.DecryptUCConnection(r, conn)
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	res, err := services.From(r).DuckDB.SampleUCTable(r, ucSpec, params.Schema, params.Table, sc.Secrets, params.Limit, params.Offset)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(res)
}
