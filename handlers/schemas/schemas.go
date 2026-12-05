package schemas

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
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
