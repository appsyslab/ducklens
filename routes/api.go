package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/health", func(r *web.Request) *web.Response {
		return web.JSON(map[string]string{"status": "ok", "engine": "duckdb"})
	})
}
