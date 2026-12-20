package models

import "time"

type Contract struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	WorkspaceID int64      `json:"workspace_id"`
	Name        string     `json:"name"`
	TargetJSON  string     `json:"target_json"`
	YAMLSpec    string     `json:"yaml_spec"`
	LastStatus  string     `json:"last_status"`
	LastRunAt   *time.Time `json:"last_run_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Contract) Table() string {
	return "contracts"
}

type ContractRun struct {
	ID          int64     `json:"id"`
	ContractID  int64     `json:"contract_id"`
	WorkspaceID int64     `json:"workspace_id"`
	UserID      int64     `json:"user_id"`
	Status      string    `json:"status"`
	RowCount    int64     `json:"row_count"`
	ErrorCount  int       `json:"error_count"`
	WarnCount   int       `json:"warn_count"`
	ResultJSON  string    `json:"result_json"`
	DurationMs  int64     `json:"duration_ms"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ContractRun) Table() string {
	return "contract_runs"
}
