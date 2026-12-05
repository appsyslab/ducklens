package summaries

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

type SummarizeRequest struct {
	SamplePercent int `json:"sample_percent"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	src, err := model.FromRoute[models.DataSource](r, "source")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewDataSource(&src)); err != nil {
		return web.Fail(err)
	}

	req, _ := r.Bind[SummarizeRequest]()
	if req.SamplePercent <= 0 || req.SamplePercent > 100 {
		req.SamplePercent = 100
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	result, err := services.From(r).DuckDB.SummarizeSource(r, src.Name, sc, req.SamplePercent)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(result)
}
