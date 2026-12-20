package workbench

import (
	"path/filepath"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

type WorkbenchQuery struct {
	Workspace int64 `json:"workspace"`
}

type WorkbenchPage struct {
	Workspaces      []models.Workspace     `json:"workspaces"`
	ActiveWorkspace models.Workspace       `json:"activeWorkspace"`
	Sources         []models.DataSource    `json:"sources"`
	S3Profiles      []models.S3Profile     `json:"s3Profiles"`
	UCConnections   []models.UCConnection  `json:"ucConnections"`
	SavedQueries    []models.SavedQuery    `json:"savedQueries"`
	Visualizations  []models.Visualization `json:"visualizations"`
	Notebooks       []models.Notebook      `json:"notebooks"`
	DataDiffs       []models.DataDiff       `json:"dataDiffs"`
	Contracts       []models.Contract       `json:"contracts"`
	History         []models.QueryHistory   `json:"history"`
	DemoPath        string                  `json:"demoPath"`
	StorageStats    duckengine.StorageStats `json:"storageStats"`
}

func (WorkbenchPage) Component() string { return "Workbench" }

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	workspaces, err := actions.EnsureWorkspaces(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	params, _ := r.Query[WorkbenchQuery]()
	activeWorkspace := workspaces[0]
	if params.Workspace > 0 {
		for _, ws := range workspaces {
			if ws.ID == params.Workspace {
				activeWorkspace = ws
				break
			}
		}
	}

	allSources, err := model.Query[models.DataSource]().
		Where("user_id", "=", user.ID).
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	sources := make([]models.DataSource, 0, len(allSources))
	for _, s := range allSources {
		if s.WorkspaceID == nil && activeWorkspace.ID == workspaces[0].ID {
			sources = append(sources, s)
		} else if s.WorkspaceID != nil && *s.WorkspaceID == activeWorkspace.ID {
			sources = append(sources, s)
		}
	}

	profiles, err := model.Query[models.S3Profile]().
		Where("user_id", "=", user.ID).
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	ucConns, err := model.Query[models.UCConnection]().
		Where("user_id", "=", user.ID).
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	savedQueries, err := model.Query[models.SavedQuery]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", activeWorkspace.ID).
		Latest("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	visualizations, err := model.Query[models.Visualization]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", activeWorkspace.ID).
		Latest("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	notebooks, err := model.Query[models.Notebook]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", activeWorkspace.ID).
		Latest("updated_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	dataDiffs, err := model.Query[models.DataDiff]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", activeWorkspace.ID).
		Latest("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	contracts, err := model.Query[models.Contract]().
		Where("user_id", "=", user.ID).
		Where("workspace_id", "=", activeWorkspace.ID).
		Latest("updated_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	allHistory, err := model.Query[models.QueryHistory]().
		Where("user_id", "=", user.ID).
		Latest("id").
		Limit(50).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	history := make([]models.QueryHistory, 0, 25)
	for _, h := range allHistory {
		if len(history) >= 25 {
			break
		}
		if h.WorkspaceID == nil && activeWorkspace.ID == workspaces[0].ID {
			history = append(history, h)
		} else if h.WorkspaceID != nil && *h.WorkspaceID == activeWorkspace.ID {
			history = append(history, h)
		}
	}

	demoPath, _ := filepath.Abs("storage/demo/sales.csv")
	storageStats, _ := services.From(r).DuckDB.StorageStats(activeWorkspace.ID)

	return inertia.RenderPage(WorkbenchPage{
		Workspaces:      workspaces,
		ActiveWorkspace: activeWorkspace,
		Sources:         sources,
		S3Profiles:      profiles,
		UCConnections:   ucConns,
		SavedQueries:    savedQueries,
		Visualizations:  visualizations,
		Notebooks:       notebooks,
		DataDiffs:       dataDiffs,
		Contracts:       contracts,
		History:         history,
		DemoPath:        demoPath,
		StorageStats:    storageStats,
	})
}
