package models

import "time"

type QueryHistory struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	WorkspaceID  *int64    `json:"workspace_id"`
	SQL          string    `json:"sql"`
	Status       string    `json:"status"`
	RowCount     int64     `json:"row_count"`
	DurationMs   int64     `json:"duration_ms"`
	ErrorMessage string    `json:"error_message"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (QueryHistory) Table() string {
	return "query_histories"
}
