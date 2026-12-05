package pykernel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/tracing"
	"go.opentelemetry.io/otel/codes"
)

// PipConfig controls which Python packages can be installed into the DuckLens venv
// and optionally points pip at a private Nexus / Artifactory PyPI repository.
type PipConfig struct {
	DefaultPackages []string
	AllowedPackages []string
	IndexURL        string
	ExtraIndexURL   string
	TrustedHosts    []string
	CertPath        string
}

type InstalledPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type PythonEnvStatus struct {
	Enabled         bool               `json:"enabled"`
	PythonBin       string             `json:"python_bin"`
	IndexURL        string             `json:"index_url"`
	ExtraIndexURL   string             `json:"extra_index_url"`
	TrustedHosts    []string           `json:"trusted_hosts"`
	CertPath        string             `json:"cert_path"`
	AllowedPackages []string           `json:"allowed_packages"`
	DefaultPackages []string           `json:"default_packages"`
	Installed       []InstalledPackage `json:"installed"`
}

// validPackageSpecRe allows standard PEP 508 package specs like:
// "requests", "pandas>=2.0,<3.0", "duckdb==1.2.0", "uvicorn[standard]~=0.30"
// while rejecting flags (--foo), paths, URLs, or shell metacharacters.
var validPackageSpecRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(\[[A-Za-z0-9._,-]+\])?([<>=!~]=?[A-Za-z0-9.*+_,-]+)*$`)
var pkgNamePrefixRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*`)

// NormalizePackageName canonicalizes a PEP 508 spec to its PEP 503 base package name.
func NormalizePackageName(spec string) string {
	trimmed := strings.TrimSpace(spec)
	m := pkgNamePrefixRe.FindString(trimmed)
	if m == "" {
		return ""
	}
	replacer := strings.NewReplacer("_", "-", ".", "-")
	return strings.ToLower(replacer.Replace(m))
}

// ValidatePackageSpec validates syntax and enforces PipConfig.AllowedPackages when configured.
func (c PipConfig) ValidatePackageSpec(spec string) error {
	s := strings.TrimSpace(spec)
	if s == "" {
		return fmt.Errorf("empty package specification")
	}
	if strings.HasPrefix(s, "-") {
		return fmt.Errorf("invalid package %q: flags are not permitted", s)
	}
	if !validPackageSpecRe.MatchString(s) {
		return fmt.Errorf("invalid package specification %q", s)
	}
	if len(c.AllowedPackages) > 0 {
		base := NormalizePackageName(s)
		allowed := false
		for _, a := range c.AllowedPackages {
			if NormalizePackageName(a) == base {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("package %q is not in DUCKLENS_PYTHON_ALLOWED_PACKAGES", base)
		}
	}
	return nil
}

// BuildPipInstallArgs builds the argument list for `pip install`, including Nexus/Artifactory flags.
func (c PipConfig) BuildPipInstallArgs(packages []string) ([]string, error) {
	if len(packages) == 0 {
		return nil, fmt.Errorf("at least one package is required")
	}
	cleaned := make([]string, 0, len(packages))
	for _, p := range packages {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if err := c.ValidatePackageSpec(p); err != nil {
			return nil, err
		}
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("at least one package is required")
	}

	args := []string{"-m", "pip", "install", "--no-input"}
	if idx := strings.TrimSpace(c.IndexURL); idx != "" {
		args = append(args, "--index-url", idx)
	}
	if extra := strings.TrimSpace(c.ExtraIndexURL); extra != "" {
		args = append(args, "--extra-index-url", extra)
	}
	for _, host := range c.TrustedHosts {
		if h := strings.TrimSpace(host); h != "" {
			args = append(args, "--trusted-host", h)
		}
	}
	if cert := strings.TrimSpace(c.CertPath); cert != "" {
		args = append(args, "--cert", cert)
	}
	args = append(args, cleaned...)
	return args, nil
}

// RedactURL strips embedded username/password credentials from Nexus/PyPI URLs before displaying them.
func RedactURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	if u.User != nil {
		u.User = url.UserPassword("***", "***")
	}
	return u.String()
}

func (m *Manager) SetPipConfig(cfg PipConfig) {
	m.mu.Lock()
	m.pipCfg = cfg
	m.mu.Unlock()
}

func (m *Manager) PipConfig() PipConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pipCfg
}

// EnsureVenv ensures a writable virtual environment exists when installing packages.
// If a dedicated venv is already resolved (configured, VIRTUAL_ENV, or .venv), it is reused.
// Otherwise, `.venv` is created in the working directory using system python3.
func (m *Manager) EnsureVenv(ctx context.Context) (string, error) {
	if m.pythonBin != "" {
		if info, err := os.Stat(m.pythonBin); err == nil && !info.IsDir() {
			return m.pythonBin, nil
		}
	}
	for _, localVenv := range []string{".venv", "venv"} {
		for _, bin := range []string{"python3", "python"} {
			p := filepath.Join(localVenv, "bin", bin)
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(p); err == nil {
					return abs, nil
				}
				return p, nil
			}
		}
	}

	basePy, err := resolvePythonBin(m.pythonBin)
	if err != nil {
		return "", err
	}

	venvDir, err := filepath.Abs(".venv")
	if err != nil {
		venvDir = ".venv"
	}

	cmd := exec.CommandContext(ctx, basePy, "-m", "venv", venvDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("creating Python virtual environment at %s: %w (%s)", venvDir, err, strings.TrimSpace(string(out)))
	}

	venvPy := filepath.Join(venvDir, "bin", "python3")
	if _, err := os.Stat(venvPy); err != nil {
		venvPy = filepath.Join(venvDir, "bin", "python")
	}
	return venvPy, nil
}

// InstallPackages installs the requested packages into the DuckLens Python venv using PipConfig.
func (m *Manager) InstallPackages(ctx context.Context, packages []string) (string, error) {
	if !m.enabled {
		return "", fmt.Errorf("Python kernel execution is disabled by server policy (DUCKLENS_ENABLE_PYTHON=false)")
	}

	cfg := m.PipConfig()
	args, err := cfg.BuildPipInstallArgs(packages)
	if err != nil {
		return "", err
	}

	ctx, span := tracing.Start(ctx, "pykernel.pip.install",
		"pip.packages", strings.Join(packages, ","),
		"pip.custom_index", cfg.IndexURL != "",
	)
	defer span.End()

	installCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	pyBin, err := m.EnsureVenv(installCtx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}

	cmd := exec.CommandContext(installCtx, pyBin, args...)
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &outBuf

	if err := cmd.Run(); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		slog.ErrorContext(ctx, "Python pip install failed.",
			"python_bin", pyBin,
			"packages", strings.Join(packages, ","),
			"index_url", RedactURL(cfg.IndexURL),
			"error", err.Error(),
		)
		return outBuf.String(), fmt.Errorf("pip install failed: %w", err)
	}

	slog.InfoContext(ctx, "Python packages installed.",
		"python_bin", pyBin,
		"packages", strings.Join(packages, ","),
		"index_url", RedactURL(cfg.IndexURL),
	)

	// Restart running kernels so new packages are immediately importable.
	m.ShutdownAll()
	return outBuf.String(), nil
}

// Status returns the resolved Python interpreter, redacted Nexus/pip config, and installed packages.
func (m *Manager) Status(ctx context.Context) PythonEnvStatus {
	cfg := m.PipConfig()
	pyBin, _ := resolvePythonBin(m.pythonBin)

	status := PythonEnvStatus{
		Enabled:         m.enabled,
		PythonBin:       pyBin,
		IndexURL:        RedactURL(cfg.IndexURL),
		ExtraIndexURL:   RedactURL(cfg.ExtraIndexURL),
		TrustedHosts:    nonNilSlice(cfg.TrustedHosts),
		CertPath:        cfg.CertPath,
		AllowedPackages: nonNilSlice(cfg.AllowedPackages),
		DefaultPackages: nonNilSlice(cfg.DefaultPackages),
		Installed:       make([]InstalledPackage, 0),
	}

	if pyBin == "" || !m.enabled {
		return status
	}

	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	out, err := exec.CommandContext(listCtx, pyBin, "-m", "pip", "list", "--format=json").Output()
	if err == nil {
		var pkgs []InstalledPackage
		if json.Unmarshal(out, &pkgs) == nil {
			status.Installed = pkgs
		}
	}
	return status
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
