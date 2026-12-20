package querycancels

import (
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type CancelRequest struct {
	QueryID string `json:"query_id"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	req, _ := r.Bind[CancelRequest]()
	cancelled := services.From(r).DuckDB.CancelQuery(user.ID, req.QueryID)
	return web.JSON(map[string]any{"cancelled": cancelled})
}
