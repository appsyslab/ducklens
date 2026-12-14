package models

import "time"

type Workspace struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Workspace) Table() string {
	return "workspaces"
}

type SavedQuery struct {
	ID                 int64     `json:"id"`
	UserID             int64     `json:"user_id"`
	WorkspaceID        int64     `json:"workspace_id"`
	Name               string    `json:"name"`
	SQL                string    `json:"sql"`
	ParamsJSON         string    `json:"params_json"`
	ResultSnapshotJSON string    `json:"result_snapshot_json"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (SavedQuery) Table() string {
	return "saved_queries"
}

type Visualization struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	WorkspaceID int64     `json:"workspace_id"`
	Name        string    `json:"name"`
	ChartType   string    `json:"chart_type"`
	SQL         string    `json:"sql"`
	ParamsJSON  string    `json:"params_json"`
	XColumn     string    `json:"x_column"`
	YColumn     string    `json:"y_column"`
	DataJSON    string    `json:"data_json"`
	ConfigJSON  string    `json:"config_json"`
	LayoutJSON  string    `json:"layout_json"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Visualization) Table() string {
	return "visualizations"
}

type Notebook struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	WorkspaceID int64     `json:"workspace_id"`
	Name        string    `json:"name"`
	CellsJSON   string    `json:"cells_json"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Notebook) Table() string {
	return "notebooks"
}
