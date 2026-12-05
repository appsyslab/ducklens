package querycancels

import (
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/services"
)

type CancelRequest struct {
	QueryID string `json:"query_id"`
}

func Store(r *web.Request) *web.Response {
	req, _ := r.Bind[CancelRequest]()
	cancelled := services.From(r).DuckDB.CancelQuery(req.QueryID)
	return web.JSON(map[string]any{"cancelled": cancelled})
}
