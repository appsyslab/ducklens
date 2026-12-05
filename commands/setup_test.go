package commands

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

func TestRunSetupLocalNonInteractive(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	var out bytes.Buffer

	err := RunSetup(context.Background(), SetupOptions{
		Mode:           "local",
		EnvFile:        envPath,
		SkipMigrate:    true,
		NonInteractive: true,
	}, strings.NewReader(""), &out, nil)
	if err != nil {
		t.Fatalf("RunSetup(local) failed: %v", err)
	}

	vars, err := godotenv.Read(envPath)
	if err != nil {
		t.Fatalf("reading generated .env: %v", err)
	}
	if vars["DUCKLENS_STORAGE_MODE"] != "local" {
		t.Fatalf("expected DUCKLENS_STORAGE_MODE=local, got %q", vars["DUCKLENS_STORAGE_MODE"])
	}
	if !strings.HasPrefix(vars["APP_KEY"], "base64:") {
		t.Fatalf("expected generated base64 APP_KEY, got %q", vars["APP_KEY"])
	}
	if vars["DATABASE_URL"] != "sqlite:storage/database.sqlite" {
		t.Fatalf("expected sqlite DATABASE_URL, got %q", vars["DATABASE_URL"])
	}
}

func TestRunSetupDuckLakeNonInteractive(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	var out bytes.Buffer

	err := RunSetup(context.Background(), SetupOptions{
		Mode:             "ducklake",
		EnvFile:          envPath,
		DatabaseURL:      "postgres://ducklens:secret@pg:5432/ducklens?sslmode=disable",
		DuckLakeDataPath: "s3://ducklens-data/prod",
		S3Region:         "us-east-1",
		S3Endpoint:       "minio:9000",
		S3AccessKey:      "minioadmin",
		S3SecretKey:      "minioadmin",
		S3UseSSL:         false,
		SkipMigrate:      true,
		NonInteractive:   true,
	}, strings.NewReader(""), &out, nil)
	if err != nil {
		t.Fatalf("RunSetup(ducklake) failed: %v", err)
	}

	vars, err := godotenv.Read(envPath)
	if err != nil {
		t.Fatalf("reading generated .env: %v", err)
	}
	if vars["DUCKLENS_STORAGE_MODE"] != "ducklake" {
		t.Fatalf("expected ducklake mode, got %q", vars["DUCKLENS_STORAGE_MODE"])
	}
	if vars["DUCKLAKE_DATA_PATH"] != "s3://ducklens-data/prod" {
		t.Fatalf("unexpected DUCKLAKE_DATA_PATH: %q", vars["DUCKLAKE_DATA_PATH"])
	}
	if vars["DUCKLAKE_S3_URL_STYLE"] != "path" {
		t.Fatalf("expected auto path URL style for custom endpoint, got %q", vars["DUCKLAKE_S3_URL_STYLE"])
	}
	if vars["DUCKLAKE_S3_USE_SSL"] != "false" {
		t.Fatalf("expected DUCKLAKE_S3_USE_SSL=false, got %q", vars["DUCKLAKE_S3_USE_SSL"])
	}
}

func TestRunSetupDuckLakeValidationFailsWithoutDataPath(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	var out bytes.Buffer

	err := RunSetup(context.Background(), SetupOptions{
		Mode:           "ducklake",
		EnvFile:        envPath,
		DatabaseURL:    "postgres://ducklens:secret@pg:5432/ducklens",
		SkipMigrate:    true,
		NonInteractive: true,
	}, strings.NewReader(""), &out, nil)
	if err == nil || !strings.Contains(err.Error(), "DUCKLAKE_DATA_PATH") {
		t.Fatalf("expected DUCKLAKE_DATA_PATH validation error, got %v", err)
	}
}

func TestRunSetupInteractivePrompts(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	var out bytes.Buffer

	// Interactive answers: mode, database URL, data path, region, endpoint, access key, secret key
	stdin := strings.Join([]string{
		"ducklake",
		"postgres://user:pass@db.example.com:5432/ducklens",
		"s3://acme-lake/ducklens",
		"us-west-2",
		"",
		"",
	}, "\n") + "\n"

	err := RunSetup(context.Background(), SetupOptions{
		EnvFile:     envPath,
		SkipMigrate: true,
	}, strings.NewReader(stdin), &out, nil)
	if err != nil {
		t.Fatalf("interactive RunSetup failed: %v", err)
	}

	vars, err := godotenv.Read(envPath)
	if err != nil {
		t.Fatalf("reading generated .env: %v", err)
	}
	if vars["DUCKLENS_STORAGE_MODE"] != "ducklake" || vars["DUCKLAKE_DATA_PATH"] != "s3://acme-lake/ducklens" {
		t.Fatalf("unexpected interactive env vars: %+v", vars)
	}
}
