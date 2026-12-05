package actions

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"github.com/appsyslab/ducklens/models"
)

func EnsureWorkspaces(ctx context.Context, userID int64) ([]models.Workspace, error) {
	workspaces, err := model.Query[models.Workspace]().
		Where("user_id", "=", userID).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading workspaces: %w", err)
	}

	if len(workspaces) == 0 {
		ws := models.Workspace{
			UserID:      userID,
			Name:        "Default Workspace",
			Description: "Primary workspace for datasets, queries, results, and visualizations.",
		}
		if err := model.Create(ctx, &ws); err != nil {
			return nil, fmt.Errorf("creating default workspace: %w", err)
		}
		workspaces = []models.Workspace{ws}
	}

	return workspaces, nil
}

// ResolveOwnedWorkspaceID returns workspaceID if it exists and belongs to userID, otherwise 0.
func ResolveOwnedWorkspaceID(ctx context.Context, userID, workspaceID int64) int64 {
	if workspaceID <= 0 {
		return 0
	}
	ok, err := model.Query[models.Workspace]().
		Where("id", "=", workspaceID).
		Where("user_id", "=", userID).
		Exists(ctx)
	if err != nil || !ok {
		return 0
	}
	return workspaceID
}
