package samples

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
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	src, err := model.FromRoute[models.DataSource](r, "source")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewDataSource(&src)); err != nil {
		return web.Fail(err)
	}

	params, _ := r.Query[SampleParams]()
	if params.Limit <= 0 {
		params.Limit = 100
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	result, err := services.From(r).DuckDB.SampleSource(r, src.Name, sc, params.Limit, params.Offset)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(result)
}
