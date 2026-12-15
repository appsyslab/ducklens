package observability

import (
	"net/http"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/pykernel"
	"github.com/appsyslab/ducklens/services"
	"github.com/appsyslab/ducklens/telemetry"
)

type ObservabilityPage struct {
	Snapshot  telemetry.TelemetrySnapshot `json:"snapshot"`
	PythonEnv pykernel.PythonEnvStatus    `json:"pythonEnv"`
}

func (ObservabilityPage) Component() string { return "Admin/Observability" }

type InstallPackagesRequest struct {
	Packages []string `json:"packages"`
}

func Show(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewObservability()); err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	snap := svc.Telemetry.Snapshot(svc.PyKernel.ActiveCount())
	pyStatus := svc.PyKernel.Status(r)

	return inertia.RenderPage(ObservabilityPage{
		Snapshot:  snap,
		PythonEnv: pyStatus,
	})
}

func Snapshot(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewObservability()); err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	return web.JSON(svc.Telemetry.Snapshot(svc.PyKernel.ActiveCount()))
}

func Clear(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewObservability()); err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	svc.Telemetry.ClearEvents()
	return web.JSON(svc.Telemetry.Snapshot(svc.PyKernel.ActiveCount()))
}

func PythonPackages(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewObservability()); err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	return web.JSON(svc.PyKernel.Status(r))
}

func InstallPythonPackages(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewObservability()); err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	if !svc.Security.PythonEnabled {
		return web.JSON(map[string]any{
			"error": "Python package installation is disabled because the Python kernel is disabled (DUCKLENS_MODE / DUCKLENS_ENABLE_PYTHON).",
		}).WithStatus(http.StatusForbidden)
	}

	req, err := r.Bind[InstallPackagesRequest]()
	if err != nil {
		return web.Fail(err)
	}

	pkgs := make([]string, 0, len(req.Packages))
	for _, raw := range req.Packages {
		for _, part := range strings.Fields(strings.ReplaceAll(raw, ",", " ")) {
			if part != "" {
				pkgs = append(pkgs, part)
			}
		}
	}

	output, installErr := svc.PyKernel.InstallPackages(r, pkgs)
	if installErr != nil {
		return web.JSON(map[string]any{
			"error":  installErr.Error(),
			"output": output,
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	return web.JSON(map[string]any{
		"installed":  true,
		"output":     output,
		"python_env": svc.PyKernel.Status(r),
	})
}
