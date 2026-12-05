package uctables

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

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	conn, err := model.FromRoute[models.UCConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessUCConnection(&conn)); err != nil {
		return web.Fail(err)
	}

	ucSpec, err := actions.DecryptUCConnection(r, conn)
	if err != nil {
		return web.Fail(err)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	tables, err := services.From(r).DuckDB.ListUCTables(r, ucSpec, sc.Secrets)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{"tables": tables})
}
