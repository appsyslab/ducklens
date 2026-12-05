package schemas

import (
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	tables, err := services.From(r).DuckDB.DescribeSources(r, sc)
	if err != nil {
		return web.JSON(map[string]any{"tables": map[string][]string{}})
	}

	return web.JSON(map[string]any{"tables": tables})
}
