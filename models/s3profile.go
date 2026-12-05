package models

import "time"

type S3Profile struct {
	ID              int64     `json:"id"`
	UserID          int64     `json:"user_id"`
	Name            string    `json:"name"`
	AuthType        string    `json:"auth_type"`
	Region          string    `json:"region"`
	Endpoint        string    `json:"endpoint"`
	URLStyle        string    `json:"url_style"`
	AWSProfile      string    `json:"aws_profile"`
	AccessKeyID     string    `json:"access_key_id"`
	SecretAccessKey string    `json:"-"`
	SessionToken    string    `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (S3Profile) Table() string {
	return "s3_profiles"
}
