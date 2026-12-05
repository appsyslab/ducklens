package models

import "time"

type UCConnection struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	Name          string    `json:"name"`
	Endpoint      string    `json:"endpoint"`
	CatalogName   string    `json:"catalog_name"`
	DefaultSchema string    `json:"default_schema"`
	AWSRegion     string    `json:"aws_region"`
	Token         string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (UCConnection) Table() string {
	return "uc_connections"
}
