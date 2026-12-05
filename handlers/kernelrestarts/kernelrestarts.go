package kernelrestarts

import (
	"fmt"

	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type RestartRequest struct {
	WorkspaceID int64 `json:"workspace_id"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	req, _ := r.Bind[RestartRequest]()
	key := fmt.Sprintf("u%d_w%d", user.ID, req.WorkspaceID)
	services.From(r).PyKernel.RestartWithContext(r, key, "manual")
	return web.JSON(map[string]any{"restarted": true})
}
