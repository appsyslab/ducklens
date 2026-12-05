package filedialogs

import (
	"bytes"
	"net/http"
	"os/exec"
	"runtime"
	"strings"

	"go.laravel.com/web"
)

type PickRequest struct {
	Mode string `json:"mode"`
}

func Store(r *web.Request) *web.Response {
	if runtime.GOOS != "darwin" {
		return web.JSON(map[string]any{
			"error": "Native Finder picker is currently supported on macOS. Please enter the local path directly.",
		}).WithStatus(http.StatusNotImplemented)
	}

	mode := "file"
	if req, err := r.Bind[PickRequest](); err == nil && strings.TrimSpace(req.Mode) != "" {
		mode = strings.ToLower(strings.TrimSpace(req.Mode))
	} else if q, err := r.Query[PickRequest](); err == nil && strings.TrimSpace(q.Mode) != "" {
		mode = strings.ToLower(strings.TrimSpace(q.Mode))
	}

	script := `POSIX path of (choose file with prompt "Select a local CSV or Parquet file")`
	if mode == "folder" {
		script = `POSIX path of (choose folder with prompt "Select a local Delta Lake, Iceberg, or data folder")`
	}

	cmd := exec.CommandContext(r, "osascript", "-e", script)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errText := stderr.String()
		if strings.Contains(errText, "User canceled") || strings.Contains(errText, "-128") {
			return web.JSON(map[string]any{
				"cancelled": true,
				"path":      "",
			})
		}

		return web.JSON(map[string]any{
			"error": "Could not open Finder dialog: " + strings.TrimSpace(errText),
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	selected := strings.TrimSpace(stdout.String())
	if mode == "folder" && len(selected) > 1 {
		selected = strings.TrimRight(selected, "/")
	}

	return web.JSON(map[string]any{
		"cancelled": false,
		"path":      selected,
	})
}
