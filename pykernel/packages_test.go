package pykernel

import (
	"os"
	"path/filepath"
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

func TestVenvPythonCandidatesWindowsAndUnix(t *testing.T) {
	winCandidates := venvPythonCandidatesForOS("/tmp/myvenv", "windows")
	if len(winCandidates) < 2 || winCandidates[0] != filepath.Join("/tmp/myvenv", "Scripts", "python.exe") {
		t.Fatalf("expected Scripts/python.exe first on windows, got %#v", winCandidates)
	}

	unixCandidates := venvPythonCandidatesForOS("/tmp/myvenv", "linux")
	if len(unixCandidates) < 3 || unixCandidates[0] != filepath.Join("/tmp/myvenv", "bin", "python3") {
		t.Fatalf("expected bin/python3 first on unix, got %#v", unixCandidates)
	}
	if unixCandidates[2] != filepath.Join("/tmp/myvenv", "Scripts", "python.exe") {
		t.Fatalf("expected Scripts/python.exe fallback candidate, got %#v", unixCandidates)
	}

	// Verify resolvePythonBin picks up <VIRTUAL_ENV>/Scripts/python.exe
	fakeVenv := t.TempDir()
	winPy := filepath.Join(fakeVenv, "Scripts", "python.exe")
	if err := os.MkdirAll(filepath.Dir(winPy), 0o755); err != nil {
		t.Fatalf("mkdir Scripts: %v", err)
	}
	if err := os.WriteFile(winPy, []byte(""), 0o755); err != nil {
		t.Fatalf("write fake python.exe: %v", err)
	}
	t.Setenv("DUCKLENS_PYTHON_BIN", "")
	t.Setenv("VIRTUAL_ENV", fakeVenv)

	got, err := resolvePythonBin("")
	if err != nil {
		t.Fatalf("resolvePythonBin failed: %v", err)
	}
	wantAbs, _ := filepath.Abs(winPy)
	if got != wantAbs {
		t.Fatalf("expected %q, got %q", wantAbs, got)
	}
}
