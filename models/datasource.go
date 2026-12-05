package models

import "time"

type DataSource struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	WorkspaceID *int64    `json:"workspace_id"`
	Name        string    `json:"name"`
	Path        string    `json:"path"`
	SourceType  string    `json:"source_type"`
	Format      string    `json:"format"`
	S3ProfileID *int64    `json:"s3_profile_id"`
	OptionsJSON string    `json:"options_json"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (DataSource) Table() string {
	return "data_sources"
}
