package services

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/pykernel"
	"github.com/appsyslab/ducklens/telemetry"
)

const (
	ModeLocal  = "local"
	ModeShared = "shared"
)

// NormalizeMode normalizes and validates DUCKLENS_MODE ("local" or "shared").
func NormalizeMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", ModeLocal:
		return ModeLocal, nil
	case ModeShared:
		return ModeShared, nil
	default:
		return "", fmt.Errorf("invalid DUCKLENS_MODE %q (expected %q or %q)", raw, ModeLocal, ModeShared)
	}
}

// IsLoopbackHost reports whether host is a local loopback address (127.0.0.1, localhost, or ::1).
func IsLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.Trim(h, "[]")
	switch h {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

// ApplyLocalBindDefault defaults SERVER_HOST to 127.0.0.1 when running in local mode
// and SERVER_HOST is not explicitly configured in the environment or .env file.
func ApplyLocalBindDefault() {
	env := config.ReadEnv(".")
	if _, ok := env.Lookup("SERVER_HOST"); ok {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(env.String("DUCKLENS_MODE", ModeLocal)))
	if mode == "" || mode == ModeLocal {
		_ = os.Setenv("SERVER_HOST", "127.0.0.1")
	}
}

func isNonServeCLI(args []string) bool {
	if len(args) <= 1 {
		return false
	}
	cmd := strings.TrimSpace(args[1])
	if cmd == "" || strings.HasPrefix(cmd, "-") || cmd == "serve" {
		return false
	}
	return true
}

type SecurityPolicy struct {
	Mode                string
	BindHost            string
	AllowedDirs         []string
	PythonEnabled       bool
	AdminEmails         []string
	RegistrationEnabled bool
}

func (p SecurityPolicy) IsLoopbackBind() bool {
	return IsLoopbackHost(p.BindHost)
}

func (p SecurityPolicy) IsSharedMode() bool {
	return strings.EqualFold(strings.TrimSpace(p.Mode), ModeShared)
}

func (p SecurityPolicy) IsAdmin(email string) bool {
	allowed := p.AdminEmails
	if raw := strings.TrimSpace(os.Getenv("DUCKLENS_ADMIN_EMAILS")); raw != "" {
		allowed = parseCSVList(raw)
	}
	if len(allowed) == 0 {
		return !p.IsSharedMode() && p.IsLoopbackBind()
	}
	normalized := strings.ToLower(strings.TrimSpace(email))
	if normalized == "" {
		return false
	}
	for _, a := range allowed {
		if a == normalized {
			return true
		}
	}
	return false
}

func (p SecurityPolicy) IsLocalPathAllowed(rawPath string) bool {
	if len(p.AllowedDirs) == 0 {
		return true
	}

	cleaned := strings.TrimSpace(rawPath)
	if cleaned == "" {
		return false
	}

	// For glob patterns like /data/events/*.parquet, validate the static base directory...
	checkPath := cleaned
	if idx := strings.IndexAny(checkPath, "*?["); idx >= 0 {
		checkPath = filepath.Dir(checkPath[:idx])
	}

	absTarget, err := filepath.Abs(checkPath)
	if err != nil {
		return false
	}
	absTarget = filepath.Clean(absTarget)

	for _, dir := range p.AllowedDirs {
		if isPathWithinDir(absTarget, dir) {
			return true
		}
	}
	return false
}

func isPathWithinDir(target, dir string) bool {
	return isPathWithinDirForOS(target, dir, runtime.GOOS == "windows")
}

func isPathWithinDirForOS(target, dir string, isWindows bool) bool {
	if isWindows {
		t := strings.ToLower(path.Clean(strings.ReplaceAll(strings.TrimSpace(target), "\\", "/")))
		d := strings.ToLower(path.Clean(strings.ReplaceAll(strings.TrimSpace(dir), "\\", "/")))
		if t == d {
			return true
		}
		// Handle Windows drive-letter paths (e.g. C:\ or C:\Data) consistently.
		if len(d) >= 2 && d[1] == ':' {
			if len(t) < 2 || t[1] != ':' || t[0] != d[0] {
				return false
			}
			d = strings.TrimSuffix(d, "/")
			t = strings.TrimSuffix(t, "/")
			if t == d {
				return true
			}
			return strings.HasPrefix(t, d+"/")
		}
		rel, err := filepath.Rel(d, t)
		if err != nil {
			return false
		}
		return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
	}

	t := filepath.Clean(target)
	d := filepath.Clean(dir)
	if t == d {
		return true
	}
	rel, err := filepath.Rel(d, t)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

type Services struct {
	DuckDB    *duckengine.Engine
	PyKernel  *pykernel.Manager
	Telemetry *telemetry.Recorder
	Security  SecurityPolicy
}

func (s *Services) Close() error {
	if s.DuckDB != nil {
		_ = s.DuckDB.Close()
	}
	if s.PyKernel != nil {
		s.PyKernel.ShutdownAll()
	}
	return nil
}

func New(env *config.Env, app *laravel.App) Services {
	memLimit := strings.TrimSpace(env.String("DUCKDB_MEMORY_LIMIT", "4GB"))
	tempDir := strings.TrimSpace(env.String("DUCKDB_TEMP_DIR", "storage/framework/duckdb_tmp"))
	if tempDir != "" {
		if absTmp, err := filepath.Abs(tempDir); err == nil {
			tempDir = absTmp
			_ = os.MkdirAll(tempDir, 0o755)
		}
	}
	maxTempSize := strings.TrimSpace(env.String("DUCKDB_MAX_TEMP_SIZE", duckengine.DefaultMaxTempDirSize))

	storageBackend := buildStorageBackend(env)

	mode := env.Value("DUCKLENS_MODE", ModeLocal, NormalizeMode)
	appEnv := strings.ToLower(strings.TrimSpace(env.String("APP_ENV", "local")))
	rawHost, hostSet := env.Lookup("SERVER_HOST")
	bindHost := strings.TrimSpace(rawHost)
	if bindHost == "" {
		if mode == ModeLocal {
			bindHost = "127.0.0.1"
		} else {
			bindHost = "0.0.0.0"
		}
	}
	if mode == ModeLocal && !IsLoopbackHost(bindHost) && !isNonServeCLI(os.Args) {
		if !(appEnv == "testing" && !hostSet) {
			_ = env.Value("SERVER_HOST", bindHost, func(raw string) (string, error) {
				return "", fmt.Errorf("non-loopback SERVER_HOST %q is not allowed when DUCKLENS_MODE=local; bind to 127.0.0.1, localhost, or ::1, or set DUCKLENS_MODE=shared", raw)
			})
		}
	}

	localLoopback := mode == ModeLocal && IsLoopbackHost(bindHost)
	pythonEnabled := env.Bool("DUCKLENS_ENABLE_PYTHON", localLoopback)
	registrationEnabled := env.Bool("DUCKLENS_ALLOW_REGISTRATION", mode == ModeLocal)
	pythonBin := strings.TrimSpace(env.String("DUCKLENS_PYTHON_BIN", ""))
	pipCfg := pykernel.PipConfig{
		DefaultPackages: parsePackageList(env.String("DUCKLENS_PYTHON_PACKAGES", "")),
		AllowedPackages: parsePackageList(env.String("DUCKLENS_PYTHON_ALLOWED_PACKAGES", "")),
		IndexURL:        strings.TrimSpace(env.String("DUCKLENS_PIP_INDEX_URL", "")),
		ExtraIndexURL:   strings.TrimSpace(env.String("DUCKLENS_PIP_EXTRA_INDEX_URL", "")),
		TrustedHosts:    parseCSVList(env.String("DUCKLENS_PIP_TRUSTED_HOST", "")),
		CertPath:        strings.TrimSpace(env.String("DUCKLENS_PIP_CERT", "")),
	}
	allowedDirs := parseAllowedDirs(env.String("DUCKLENS_ALLOWED_DIRS", ""))
	adminEmails := parseCSVList(env.String("DUCKLENS_ADMIN_EMAILS", ""))
	slowQueryMs := int64(env.Int("DUCKLENS_SLOW_QUERY_MS", 250))
	sandboxEnabled := mode == ModeShared || len(allowedDirs) > 0

	rec := telemetry.NewRecorderWithEnv(telemetry.EnvConfig{
		AppName:              env.String("APP_NAME", "DuckLens"),
		AppEnv:               env.String("APP_ENV", "local"),
		SlowQueryThresholdMs: slowQueryMs,
		ServiceName:          env.String("OTEL_SERVICE_NAME", ""),
		OTLPEndpoint:         env.String("OTEL_EXPORTER_OTLP_ENDPOINT", ""),
		OTLPTracesEndpoint:   env.String("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", ""),
		SDKDisabled:          env.Bool("OTEL_SDK_DISABLED", false),
		Sampler:              env.String("OTEL_TRACES_SAMPLER", ""),
		SamplerArg:           env.String("OTEL_TRACES_SAMPLER_ARG", ""),
		ResourceAttributes:   env.String("OTEL_RESOURCE_ATTRIBUTES", ""),
		LogLevel:             env.String("LOG_LEVEL", "info"),
		LogFormat:            env.String("LOG_FORMAT", "text"),
		LogChannel:           env.String("LOG_CHANNEL", "stderr"),
	})

	engine := duckengine.NewWithOptions(duckengine.Options{
		QueryTimeout:   45 * time.Second,
		MemoryLimit:    memLimit,
		TempDir:        tempDir,
		MaxTempDirSize: maxTempSize,
		Storage:        storageBackend,
		Telemetry:      rec,
		SandboxEnabled: sandboxEnabled,
		AllowedDirs:    allowedDirs,
	})
	kernelMgr := pykernel.NewManagerWithPython(pythonEnabled, pythonBin)
	kernelMgr.SetPipConfig(pipCfg)
	kernelMgr.SetRestartHook(rec.RecordKernelRestart)

	return Services{
		DuckDB:    engine,
		PyKernel:  kernelMgr,
		Telemetry: rec,
		Security: SecurityPolicy{
			Mode:                mode,
			BindHost:            bindHost,
			AllowedDirs:         allowedDirs,
			PythonEnabled:       pythonEnabled,
			AdminEmails:         adminEmails,
			RegistrationEnabled: registrationEnabled,
		},
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// StorageEnvParser populates and validates backend-specific settings on cfg
// from env during startup (allowing external modules like ducklens-cloud to
// register fail-fast boot validation for custom storage modes).
type StorageEnvParser func(env *config.Env, cfg *duckengine.StorageConfig)

var (
	envParserMu      sync.RWMutex
	storageEnvParser = map[string]StorageEnvParser{}
)

// RegisterStorageEnvParser registers an env parser/validator for a custom storage mode.
func RegisterStorageEnvParser(mode string, parser StorageEnvParser) {
	key := strings.ToLower(strings.TrimSpace(mode))
	if key == "" || parser == nil {
		return
	}
	envParserMu.Lock()
	defer envParserMu.Unlock()
	storageEnvParser[key] = parser
}

func buildStorageBackend(env *config.Env) duckengine.StorageBackend {
	mode := env.Value("DUCKLENS_STORAGE_MODE", duckengine.StorageModeLocal, func(raw string) (string, error) {
		m, err := duckengine.NormalizeStorageMode(raw)
		if err != nil {
			return "", fmt.Errorf("must be one of: %s", strings.Join(duckengine.RegisteredStorageModes(), ", "))
		}
		return m, nil
	})

	cfg := duckengine.StorageConfig{
		Mode:           mode,
		DataDir:        strings.TrimSpace(env.String("DUCKDB_WORKSPACES_DIR", "storage/app/private/workspaces")),
		MaxTempDirSize: strings.TrimSpace(env.String("DUCKDB_MAX_TEMP_SIZE", duckengine.DefaultMaxTempDirSize)),
		MaxWorkspaceMB: int64(env.Int("DUCKDB_MAX_WORKSPACE_MB", int(duckengine.DefaultMaxWorkspaceMB))),
		MinFreeDiskMB:  int64(env.Int("DUCKDB_MIN_FREE_DISK_MB", int(duckengine.DefaultMinFreeDiskMB))),
		Extra:          map[string]any{},
	}

	envParserMu.RLock()
	parser := storageEnvParser[mode]
	envParserMu.RUnlock()
	if parser != nil {
		parser(env, &cfg)
	}

	backend, err := duckengine.NewStorageBackend(cfg)
	if err != nil {
		// Validation errors for custom modes are recorded on env so laravel.New fails fast.
		return &duckengine.MemoryStorageBackend{}
	}
	return backend
}

func parseAllowedDirs(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	dirs := make([]string, 0)
	for _, part := range strings.Split(trimmed, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			dirs = append(dirs, filepath.Clean(abs))
		}
	}

	// Always allow app-managed uploads and bundled demo dataset when allow-list is active...
	for _, builtin := range []string{"storage/app/private/uploads", "storage/demo"} {
		if abs, err := filepath.Abs(builtin); err == nil {
			dirs = append(dirs, filepath.Clean(abs))
		}
	}
	return dirs
}

func parseCSVList(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	out := make([]string, 0)
	for _, part := range strings.Split(trimmed, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parsePackageList(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	// Support both comma-separated and whitespace-separated package lists.
	replaced := strings.ReplaceAll(trimmed, ",", " ")
	fields := strings.Fields(replaced)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
