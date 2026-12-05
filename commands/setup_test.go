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

func TestRunSetupInteractivePrompts(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	var out bytes.Buffer

	stdin := "memory\nsqlite::memory:\n"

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
	if vars["DUCKLENS_STORAGE_MODE"] != "memory" || vars["DATABASE_URL"] != "sqlite::memory:" {
		t.Fatalf("unexpected interactive env vars: %+v", vars)
	}
}
