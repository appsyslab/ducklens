package actions

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"app/models"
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
