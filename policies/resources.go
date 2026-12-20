package policies

import (
	"context"

	"go.laravel.com/auth"

	"github.com/appsyslab/ducklens/models"
)

// owns hides private records from unauthorized users with a 404 Not Found response.
// When shared or team workspaces are introduced, extend this check in one place.
func owns(user *models.User, ownerID int64) error {
	if user.ID != ownerID {
		return auth.DenyAsNotFound()
	}
	return nil
}

func ViewDataSource(source *models.DataSource) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, source.UserID)
	}
}

func UpdateDataSource(source *models.DataSource) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, source.UserID)
	}
}

func DeleteDataSource(source *models.DataSource) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, source.UserID)
	}
}

func AccessWorkspace(ws *models.Workspace) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, ws.UserID)
	}
}

func DeleteWorkspace(ws *models.Workspace) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, ws.UserID)
	}
}

func DeleteSavedQuery(sq *models.SavedQuery) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, sq.UserID)
	}
}

func UpdateVisualization(viz *models.Visualization) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, viz.UserID)
	}
}

func DeleteVisualization(viz *models.Visualization) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, viz.UserID)
	}
}

func AccessNotebook(nb *models.Notebook) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, nb.UserID)
	}
}

func UpdateNotebook(nb *models.Notebook) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, nb.UserID)
	}
}

func DeleteNotebook(nb *models.Notebook) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, nb.UserID)
	}
}

func DeleteS3Profile(profile *models.S3Profile) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, profile.UserID)
	}
}

func AccessUCConnection(conn *models.UCConnection) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, conn.UserID)
	}
}

func DeleteUCConnection(conn *models.UCConnection) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, conn.UserID)
	}
}

func DeleteDataDiff(diff *models.DataDiff) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, diff.UserID)
	}
}

func AccessContract(contract *models.Contract) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, contract.UserID)
	}
}

func DeleteContract(contract *models.Contract) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return owns(user, contract.UserID)
	}
}
