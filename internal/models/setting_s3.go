package models

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// S3 holds S3-compatible object storage config.
// JSON tags are the DB setting keys read by GetSettingByGroup.
type S3 struct {
	Enabled   bool   `json:"s3_enabled"`
	Endpoint  string `json:"s3_endpoint"`
	Region    string `json:"s3_region"`
	Bucket    string `json:"s3_bucket"`
	AccessKey string `json:"s3_access_key"`
	SecretKey string `json:"s3_secret_key"`
	PublicURL string `json:"s3_public_url"`
}

// Validate returns an error when S3 is enabled but required fields are missing.
func (s S3) Validate() error {
	if !s.Enabled {
		return nil
	}
	return validation.ValidateStruct(&s,
		validation.Field(&s.Endpoint, validation.Required),
		validation.Field(&s.Bucket, validation.Required),
		validation.Field(&s.AccessKey, validation.Required),
		validation.Field(&s.SecretKey, validation.Required),
	)
}
