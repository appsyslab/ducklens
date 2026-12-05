package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/dashboards"
	"app/handlers/datasources"
	"app/handlers/filedialogs"
	"app/handlers/kernelrestarts"
	"app/handlers/notebookcells"
	"app/handlers/notebookexports"
	"app/handlers/notebooks"
	"app/handlers/observability"
	"app/handlers/queries"
	"app/handlers/querycancels"
	"app/handlers/queryexports"
	"app/handlers/querysummaries"
	"app/handlers/registrations"
	"app/handlers/s3browser"
	"app/handlers/s3profiles"
	"app/handlers/samples"
	"app/handlers/savedqueries"
	"app/handlers/schemas"
	"app/handlers/sessions"
	"app/handlers/summaries"
	"app/handlers/ucconnections"
	"app/handlers/ucsamples"
	"app/handlers/ucsummaries"
	"app/handlers/uctables"
	"app/handlers/visualizations"
	"app/handlers/workbench"
	"app/handlers/workspaces"
	"app/handlers/workspacestorage"
	"app/handlers/zipuploads"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Inertia("/", "Home").Name("home")
	route.Inertia("/features", "Features").Name("features")
	route.Inertia("/faq", "Faq").Name("faq")

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
		route.Get("/register", registrations.Create).Name("register")
		route.Post("/register", registrations.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/workbench", workbench.Show).Name("dashboard")
		route.Get("/admin/observability", observability.Show).Name("admin.observability")
		route.Get("/admin/observability/snapshot", observability.Snapshot).Name("admin.observability.snapshot")
		route.Post("/admin/observability/clear", observability.Clear).Name("admin.observability.clear")
		route.Get("/admin/python/packages", observability.PythonPackages).Name("admin.python.packages")
		route.Post("/admin/python/install", observability.InstallPythonPackages).Name("admin.python.install")
		route.Post("/logout", sessions.Destroy).Name("logout")

		route.Post("/sources", datasources.Store).Name("sources.store")
		route.Post("/sources/upload-zip", zipuploads.Store).Limits(web.Limits{Uploads: 128 << 20}).Name("sources.uploadzip")
		route.Delete("/sources/{source}", datasources.Destroy).Name("sources.destroy")
		route.Get("/sources/{source}/sample", samples.Show).Name("sources.sample")
		route.Post("/sources/{source}/summarize", summaries.Store).Name("sources.summarize")
		route.Post("/local-files/pick", filedialogs.Store).Name("localfiles.pick")

		route.Post("/workspaces", workspaces.Store).Name("workspaces.store")
		route.Delete("/workspaces/{workspace}", workspaces.Destroy).Name("workspaces.destroy")
		route.Get("/workspaces/{workspace}/storage", workspacestorage.Show).Name("workspaces.storage.show")
		route.Post("/workspaces/{workspace}/storage/compact", workspacestorage.Compact).Name("workspaces.storage.compact")
		route.Post("/workspaces/{workspace}/storage/reset", workspacestorage.Reset).Name("workspaces.storage.reset")
		route.Post("/workspaces/{workspace}/saved-queries", savedqueries.Store).Name("savedqueries.store")
		route.Delete("/saved-queries/{savedQuery}", savedqueries.Destroy).Name("savedqueries.destroy")
		route.Post("/workspaces/{workspace}/visualizations", visualizations.Store).Name("visualizations.store")
		route.Delete("/visualizations/{visualization}", visualizations.Destroy).Name("visualizations.destroy")
		route.Post("/workspaces/{workspace}/dashboard/refresh", dashboards.Store).Name("dashboards.refresh")

		route.Post("/workspaces/{workspace}/notebooks", notebooks.Store).Name("notebooks.store")
		route.Put("/notebooks/{notebook}", notebooks.Update).Name("notebooks.update")
		route.Delete("/notebooks/{notebook}", notebooks.Destroy).Name("notebooks.destroy")
		route.Get("/notebooks/{notebook}/export", notebookexports.Show).Name("notebooks.export")
		route.Post("/notebooks/run-cell", notebookcells.Store).Name("notebooks.runcell")
		route.Post("/notebooks/restart-kernel", kernelrestarts.Store).Name("notebooks.restartkernel")

		route.Post("/s3-profiles", s3profiles.Store).Name("s3profiles.store")
		route.Delete("/s3-profiles/{profile}", s3profiles.Destroy).Name("s3profiles.destroy")
		route.Post("/s3/browse", s3browser.Store).Name("s3.browse")

		route.Post("/uc-connections", ucconnections.Store).Name("ucconnections.store")
		route.Delete("/uc-connections/{connection}", ucconnections.Destroy).Name("ucconnections.destroy")
		route.Get("/uc-connections/{connection}/tables", uctables.Index).Name("ucconnections.tables")
		route.Get("/uc-connections/{connection}/sample", ucsamples.Show).Name("ucconnections.sample")
		route.Post("/uc-connections/{connection}/summarize", ucsummaries.Store).Name("ucconnections.summarize")

		route.Get("/schema", schemas.Index).Name("schema.index")
		route.Post("/queries/execute", queries.Store).Name("queries.execute")
		route.Post("/queries/cancel", querycancels.Store).Name("queries.cancel")
		route.Post("/queries/summarize", querysummaries.Store).Name("queries.summarize")
		route.Post("/queries/export", queryexports.Store).Name("queries.export")
	})
}
