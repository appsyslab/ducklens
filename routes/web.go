package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/handlers/ai"
	"github.com/appsyslab/ducklens/handlers/contracts"
	"github.com/appsyslab/ducklens/handlers/dashboards"
	"github.com/appsyslab/ducklens/handlers/datadiffs"
	"github.com/appsyslab/ducklens/handlers/datasources"
	"github.com/appsyslab/ducklens/handlers/dbtables"
	"github.com/appsyslab/ducklens/handlers/filedialogs"
	"github.com/appsyslab/ducklens/handlers/fileuploads"
	"github.com/appsyslab/ducklens/handlers/kernelrestarts"
	"github.com/appsyslab/ducklens/handlers/notebookcells"
	"github.com/appsyslab/ducklens/handlers/notebookexports"
	"github.com/appsyslab/ducklens/handlers/notebooks"
	"github.com/appsyslab/ducklens/handlers/observability"
	"github.com/appsyslab/ducklens/handlers/queries"
	"github.com/appsyslab/ducklens/handlers/querycancels"
	"github.com/appsyslab/ducklens/handlers/queryexports"
	"github.com/appsyslab/ducklens/handlers/querysummaries"
	"github.com/appsyslab/ducklens/handlers/registrations"
	"github.com/appsyslab/ducklens/handlers/s3browser"
	"github.com/appsyslab/ducklens/handlers/s3profiles"
	"github.com/appsyslab/ducklens/handlers/samples"
	"github.com/appsyslab/ducklens/handlers/savedqueries"
	"github.com/appsyslab/ducklens/handlers/schemas"
	"github.com/appsyslab/ducklens/handlers/sessions"
	"github.com/appsyslab/ducklens/handlers/summaries"
	"github.com/appsyslab/ducklens/handlers/ucconnections"
	"github.com/appsyslab/ducklens/handlers/ucsamples"
	"github.com/appsyslab/ducklens/handlers/ucsummaries"
	"github.com/appsyslab/ducklens/handlers/uctables"
	"github.com/appsyslab/ducklens/handlers/visualizations"
	"github.com/appsyslab/ducklens/handlers/workbench"
	"github.com/appsyslab/ducklens/handlers/workspaces"
	"github.com/appsyslab/ducklens/handlers/workspacestorage"
	"github.com/appsyslab/ducklens/handlers/workspacetables"
	"github.com/appsyslab/ducklens/handlers/zipuploads"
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
		route.Post("/sources/upload", fileuploads.Store).Limits(web.Limits{Uploads: 256 << 20}).Name("sources.upload")
		route.Post("/sources/upload-zip", zipuploads.Store).Limits(web.Limits{Uploads: 128 << 20}).Name("sources.uploadzip")
		route.Patch("/sources/{source}", datasources.Update).Name("sources.update")
		route.Delete("/sources/{source}", datasources.Destroy).Name("sources.destroy")
		route.Get("/sources/{source}/sample", samples.Show).Name("sources.sample")
		route.Post("/sources/{source}/summarize", summaries.Store).Name("sources.summarize")
		route.Get("/sources/{source}/tables", dbtables.Index).Name("sources.tables.index")
		route.Get("/sources/{source}/tables/sample", dbtables.Sample).Name("sources.tables.sample")
		route.Post("/sources/{source}/tables/summarize", dbtables.Summarize).Name("sources.tables.summarize")
		route.Post("/local-files/pick", filedialogs.Store).Name("localfiles.pick")
		route.Post("/local-files/browse", filedialogs.Browse).Name("localfiles.browse")

		route.Post("/workspaces", workspaces.Store).Name("workspaces.store")
		route.Delete("/workspaces/{workspace}", workspaces.Destroy).Name("workspaces.destroy")
		route.Get("/workspaces/{workspace}/storage", workspacestorage.Show).Name("workspaces.storage.show")
		route.Post("/workspaces/{workspace}/storage/compact", workspacestorage.Compact).Name("workspaces.storage.compact")
		route.Post("/workspaces/{workspace}/storage/reset", workspacestorage.Reset).Name("workspaces.storage.reset")
		route.Get("/workspaces/{workspace}/tables", workspacetables.Index).Name("workspaces.tables.index")
		route.Get("/workspaces/{workspace}/tables/sample", workspacetables.Sample).Name("workspaces.tables.sample")
		route.Post("/workspaces/{workspace}/tables/summarize", workspacetables.Summarize).Name("workspaces.tables.summarize")
		route.Delete("/workspaces/{workspace}/tables", workspacetables.Destroy).Name("workspaces.tables.destroy")
		route.Post("/workspaces/{workspace}/tables/drop", workspacetables.Destroy).Name("workspaces.tables.drop")
		route.Post("/workspaces/{workspace}/saved-queries", savedqueries.Store).Name("savedqueries.store")
		route.Delete("/saved-queries/{savedQuery}", savedqueries.Destroy).Name("savedqueries.destroy")
		route.Post("/workspaces/{workspace}/diffs/run", datadiffs.Run).Name("datadiffs.run")
		route.Post("/workspaces/{workspace}/diffs", datadiffs.Store).Name("datadiffs.store")
		route.Delete("/diffs/{diff}", datadiffs.Destroy).Name("datadiffs.destroy")
		route.Post("/workspaces/{workspace}/contracts/generate", contracts.Generate).Name("contracts.generate")
		route.Post("/workspaces/{workspace}/ai/chat", ai.Chat).Name("ai.chat")
		route.Post("/workspaces/{workspace}/ai/fix-sql", ai.FixSQL).Name("ai.fixsql")
		route.Post("/workspaces/{workspace}/contracts", contracts.Store).Name("contracts.store")
		route.Put("/contracts/{contract}", contracts.Update).Name("contracts.update")
		route.Delete("/contracts/{contract}", contracts.Destroy).Name("contracts.destroy")
		route.Post("/contracts/{contract}/run", contracts.Run).Name("contracts.run")
		route.Get("/contracts/{contract}/runs", contracts.Runs).Name("contracts.runs")
		route.Post("/workspaces/{workspace}/visualizations", visualizations.Store).Name("visualizations.store")
		route.Patch("/visualizations/{visualization}", visualizations.Update).Name("visualizations.update")
		route.Delete("/visualizations/{visualization}", visualizations.Destroy).Name("visualizations.destroy")
		route.Post("/workspaces/{workspace}/dashboard/refresh", dashboards.Store).Name("dashboards.refresh")
		route.Put("/workspaces/{workspace}/dashboard/layout", dashboards.UpdateLayout).Name("dashboards.layout")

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
