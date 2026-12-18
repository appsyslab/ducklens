package pykernel

import (
	"strings"
	"testing"
)

func TestSanitizedPythonEnvExcludesServerSecrets(t *testing.T) {
	t.Setenv("APP_KEY", "super-secret-app-key")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost/db")
	t.Setenv("PATH", "/usr/bin:/bin")

	env := sanitizedPythonEnv()
	var hasPath bool
	for _, kv := range env {
		if strings.HasPrefix(kv, "APP_KEY=") || strings.HasPrefix(kv, "DATABASE_URL=") {
			t.Fatalf("expected server secret to be excluded from Python env, found %q", kv)
		}
		if kv == "PATH=/usr/bin:/bin" {
			hasPath = true
		}
	}
	if !hasPath {
		t.Fatalf("expected PATH to be preserved in sanitized Python env, got %v", env)
	}
}
