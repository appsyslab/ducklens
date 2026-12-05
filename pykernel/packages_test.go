package pykernel

import (
	"reflect"
	"testing"
)

func TestPipConfigValidationAndAllowlist(t *testing.T) {
	cfg := PipConfig{
		AllowedPackages: []string{"requests", "scikit_learn", "duckdb"},
	}

	if err := cfg.ValidatePackageSpec("requests>=2.31.0"); err != nil {
		t.Fatalf("expected requests to be allowed, got: %v", err)
	}
	// PEP 503 normalization: scikit-learn matches scikit_learn
	if err := cfg.ValidatePackageSpec("scikit-learn==1.5.0"); err != nil {
		t.Fatalf("expected normalized scikit-learn to be allowed, got: %v", err)
	}
	if err := cfg.ValidatePackageSpec("boto3"); err == nil {
		t.Fatalf("expected boto3 to be rejected by allowlist")
	}
	if err := cfg.ValidatePackageSpec("--index-url=http://evil"); err == nil {
		t.Fatalf("expected flag injection to be rejected")
	}
	if err := cfg.ValidatePackageSpec("requests; rm -rf /"); err == nil {
		t.Fatalf("expected shell metacharacters to be rejected")
	}
}

func TestBuildPipInstallArgsWithNexusRepo(t *testing.T) {
	cfg := PipConfig{
		IndexURL:      "https://nexus.corp.local/repository/pypi-group/simple",
		ExtraIndexURL: "https://nexus.corp.local/repository/internal-wheels/simple",
		TrustedHosts:  []string{"nexus.corp.local", "artifacts.corp.local"},
		CertPath:      "/etc/ssl/certs/corp-ca.pem",
	}

	args, err := cfg.BuildPipInstallArgs([]string{"requests>=2.31", "duckdb"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{
		"-m", "pip", "install", "--no-input",
		"--index-url", "https://nexus.corp.local/repository/pypi-group/simple",
		"--extra-index-url", "https://nexus.corp.local/repository/internal-wheels/simple",
		"--trusted-host", "nexus.corp.local",
		"--trusted-host", "artifacts.corp.local",
		"--cert", "/etc/ssl/certs/corp-ca.pem",
		"requests>=2.31", "duckdb",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("pip args mismatch:\ngot:  %#v\nwant: %#v", args, want)
	}
}

func TestRedactURL(t *testing.T) {
	got := RedactURL("https://svc_user:supersecret@nexus.corp.local/repository/pypi-group/simple")
	want := "https://%2A%2A%2A:%2A%2A%2A@nexus.corp.local/repository/pypi-group/simple"
	if got != want {
		t.Fatalf("RedactURL mismatch: got %q, want %q", got, want)
	}
	if got2 := RedactURL("https://nexus.corp.local/repository/pypi/simple"); got2 != "https://nexus.corp.local/repository/pypi/simple" {
		t.Fatalf("unexpected redaction of credential-free URL: %q", got2)
	}
}
