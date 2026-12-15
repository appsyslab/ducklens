package services

import (
	"path/filepath"
	"testing"

	"go.laravel.com/config"
)

func TestIsPathWithinDirWindowsEdgeCases(t *testing.T) {
	cases := []struct {
		name   string
		target string
		dir    string
		want   bool
	}{
		{
			name:   "drive root allows nested file",
			target: `C:\Data\sales.parquet`,
			dir:    `C:\`,
			want:   true,
		},
		{
			name:   "drive root allows itself",
			target: `C:\`,
			dir:    `C:\`,
			want:   true,
		},
		{
			name:   "case-insensitive drive and path match",
			target: `c:\DATA\SubDir\orders.csv`,
			dir:    `C:\Data`,
			want:   true,
		},
		{
			name:   "forward slashes normalized on windows",
			target: `C:/Data/orders.parquet`,
			dir:    `C:\Data`,
			want:   true,
		},
		{
			name:   "sibling prefix rejected",
			target: `C:\Data2\orders.parquet`,
			dir:    `C:\Data`,
			want:   false,
		},
		{
			name:   "different drive rejected",
			target: `D:\Data\orders.parquet`,
			dir:    `C:\`,
			want:   false,
		},
		{
			name:   "dot-dot traversal rejected",
			target: `C:\Data\..\Secret\keys.csv`,
			dir:    `C:\Data`,
			want:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPathWithinDirForOS(tc.target, tc.dir, true); got != tc.want {
				t.Fatalf("isPathWithinDirForOS(%q, %q, true) = %v, want %v", tc.target, tc.dir, got, tc.want)
			}
		})
	}
}

func TestSecurityPolicyIsLocalPathAllowedUnixAndGlobs(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()

	policy := SecurityPolicy{AllowedDirs: []string{base}}
	if !policy.IsLocalPathAllowed(filepath.Join(base, "nested", "*.parquet")) {
		t.Fatalf("expected glob under allowed dir to be permitted")
	}
	if policy.IsLocalPathAllowed(filepath.Join(other, "secret.parquet")) {
		t.Fatalf("expected path outside allowed dir to be rejected")
	}
	if policy.IsLocalPathAllowed(filepath.Join(base, "..", filepath.Base(other), "secret.parquet")) {
		t.Fatalf("expected traversal outside allowed dir to be rejected")
	}
	if !isPathWithinDirForOS("/data/sales.parquet", "/", false) {
		t.Fatalf("expected unix root '/' to allow nested path")
	}
}

func TestDeploymentModeDefaultsAndLoopbackGuard(t *testing.T) {
	t.Setenv("DUCKLENS_ADMIN_EMAILS", "")

	t.Run("local loopback defaults", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"APP_ENV":               "local",
			"DUCKLENS_STORAGE_MODE": "memory",
		})
		svc := New(env, nil)
		defer svc.Close()

		if err := env.Err(); err != nil {
			t.Fatalf("expected no config error in local loopback mode, got: %v", err)
		}
		if svc.Security.Mode != ModeLocal {
			t.Fatalf("expected Mode=%q, got %q", ModeLocal, svc.Security.Mode)
		}
		if svc.Security.BindHost != "127.0.0.1" {
			t.Fatalf("expected default local BindHost=127.0.0.1, got %q", svc.Security.BindHost)
		}
		if !svc.Security.IsLoopbackBind() || svc.Security.IsSharedMode() {
			t.Fatalf("unexpected mode helpers: loopback=%v shared=%v", svc.Security.IsLoopbackBind(), svc.Security.IsSharedMode())
		}
		if !svc.Security.PythonEnabled {
			t.Fatalf("expected PythonEnabled=true by default in local loopback mode")
		}
		if !svc.Security.RegistrationEnabled {
			t.Fatalf("expected RegistrationEnabled=true by default in local mode")
		}
		if svc.DuckDB.SandboxEnabled {
			t.Fatalf("expected DuckDB.SandboxEnabled=false in local mode without allowed dirs")
		}
		if !svc.Security.IsAdmin("anyone@local.test") {
			t.Fatalf("expected empty DUCKLENS_ADMIN_EMAILS to allow admin in local loopback mode")
		}
	})

	t.Run("shared mode defaults", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"APP_ENV":               "production",
			"DUCKLENS_MODE":         "shared",
			"SERVER_HOST":           "0.0.0.0",
			"DUCKLENS_STORAGE_MODE": "memory",
		})
		svc := New(env, nil)
		defer svc.Close()

		if err := env.Err(); err != nil {
			t.Fatalf("expected no config error in shared mode, got: %v", err)
		}
		if svc.Security.Mode != ModeShared || !svc.Security.IsSharedMode() {
			t.Fatalf("expected shared mode, got %q", svc.Security.Mode)
		}
		if svc.Security.IsLoopbackBind() {
			t.Fatalf("expected 0.0.0.0 not to be loopback")
		}
		if svc.Security.PythonEnabled {
			t.Fatalf("expected PythonEnabled=false by default in shared mode")
		}
		if svc.Security.RegistrationEnabled {
			t.Fatalf("expected RegistrationEnabled=false by default in shared mode")
		}
		if !svc.DuckDB.SandboxEnabled {
			t.Fatalf("expected DuckDB.SandboxEnabled=true in shared mode")
		}
		if svc.Security.IsAdmin("anyone@example.com") {
			t.Fatalf("expected empty DUCKLENS_ADMIN_EMAILS to deny everyone in shared mode")
		}
	})

	t.Run("local mode refuses non-loopback bind", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"APP_ENV":               "production",
			"DUCKLENS_MODE":         "local",
			"SERVER_HOST":           "0.0.0.0",
			"DUCKLENS_STORAGE_MODE": "memory",
		})
		svc := New(env, nil)
		defer svc.Close()

		if err := env.Err(); err == nil {
			t.Fatalf("expected non-loopback SERVER_HOST in local mode to fail fast")
		}
		if svc.Security.PythonEnabled {
			t.Fatalf("expected PythonEnabled=false when non-loopback")
		}
		if svc.Security.IsAdmin("anyone@example.com") {
			t.Fatalf("expected IsAdmin=false when non-loopback and DUCKLENS_ADMIN_EMAILS empty")
		}
	})

	t.Run("invalid DUCKLENS_MODE fails fast", func(t *testing.T) {
		env := config.NewEnv(map[string]string{
			"DUCKLENS_MODE":         "invalid-mode",
			"DUCKLENS_STORAGE_MODE": "memory",
		})
		svc := New(env, nil)
		defer svc.Close()

		if err := env.Err(); err == nil {
			t.Fatalf("expected invalid DUCKLENS_MODE to fail fast")
		}
	})

	t.Run("explicit admin allowlist in shared mode", func(t *testing.T) {
		policy := SecurityPolicy{
			Mode:        ModeShared,
			BindHost:    "127.0.0.1",
			AdminEmails: []string{"admin@example.com"},
		}
		if !policy.IsAdmin("ADMIN@example.com") {
			t.Fatalf("expected listed admin email to be allowed")
		}
		if policy.IsAdmin("user@example.com") {
			t.Fatalf("expected unlisted email to be denied")
		}
		emptyPolicy := SecurityPolicy{
			Mode:     ModeShared,
			BindHost: "127.0.0.1",
		}
		if emptyPolicy.IsAdmin("admin@example.com") {
			t.Fatalf("expected empty allowlist in shared mode to deny even on loopback")
		}
	})
}
