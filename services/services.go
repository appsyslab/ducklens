package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/duckengine"
	"app/pykernel"
	"app/telemetry"
)

type SecurityPolicy struct {
	AllowedDirs   []string
	PythonEnabled bool
	AdminEmails   []string
}

func (p SecurityPolicy) IsAdmin(email string) bool {
	allowed := p.AdminEmails
	if raw := strings.TrimSpace(os.Getenv("DUCKLENS_ADMIN_EMAILS")); raw != "" {
		allowed = parseCSVList(raw)
	}
	if len(allowed) == 0 {
		return true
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
		if absTarget == dir || strings.HasPrefix(absTarget, dir+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

type Services struct {
	DuckDB    *duckengine.Engine
	PyKernel  *pykernel.Manager
	Telemetry *telemetry.Recorder
	Security  SecurityPolicy
}

func (s *Services) Close() error {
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

	pythonEnabled := env.Bool("DUCKLENS_ENABLE_PYTHON", true)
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
	})
	kernelMgr := pykernel.NewManagerWithPython(pythonEnabled, pythonBin)
	kernelMgr.SetPipConfig(pipCfg)
	kernelMgr.SetRestartHook(rec.RecordKernelRestart)

	return Services{
		DuckDB:    engine,
		PyKernel:  kernelMgr,
		Telemetry: rec,
		Security: SecurityPolicy{
			AllowedDirs:   allowedDirs,
			PythonEnabled: pythonEnabled,
			AdminEmails:   adminEmails,
		},
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func buildStorageBackend(env *config.Env) duckengine.StorageBackend {
	mode := env.Value("DUCKLENS_STORAGE_MODE", duckengine.StorageModeLocal, func(raw string) (string, error) {
		m, err := duckengine.NormalizeStorageMode(raw)
		if err != nil {
			return "", errors.New("must be one of: local, ducklake, memory")
		}
		return m, nil
	})

	cfg := duckengine.StorageConfig{
		Mode:           mode,
		DataDir:        strings.TrimSpace(env.String("DUCKDB_WORKSPACES_DIR", "storage/app/private/workspaces")),
		MaxTempDirSize: strings.TrimSpace(env.String("DUCKDB_MAX_TEMP_SIZE", duckengine.DefaultMaxTempDirSize)),
		MaxWorkspaceMB: int64(env.Int("DUCKDB_MAX_WORKSPACE_MB", int(duckengine.DefaultMaxWorkspaceMB))),
		MinFreeDiskMB:  int64(env.Int("DUCKDB_MIN_FREE_DISK_MB", int(duckengine.DefaultMinFreeDiskMB))),
	}

	if mode == duckengine.StorageModeDuckLake {
		dataPath := env.Require("DUCKLAKE_DATA_PATH")
		if dataPath != "" {
			dataPath = env.Value("DUCKLAKE_DATA_PATH", dataPath, func(raw string) (string, error) {
				lower := strings.ToLower(strings.TrimSpace(raw))
				if !strings.HasPrefix(lower, "s3://") && !strings.HasPrefix(lower, "gs://") && !strings.HasPrefix(lower, "az://") && !strings.HasPrefix(lower, "r2://") {
					return "", errors.New("must be an object-store URI such as s3://bucket/prefix")
				}
				return strings.TrimSpace(raw), nil
			})
		}

		// Reuse DATABASE_URL (PostgreSQL/file SQLite) by default, with optional DUCKLAKE_CATALOG_URL override.
		catalogVar := "DUCKLAKE_CATALOG_URL"
		catalogURL, hasOverride := env.Lookup("DUCKLAKE_CATALOG_URL")
		if !hasOverride {
			if dbURL, hasDB := env.Lookup("DATABASE_URL"); hasDB {
				catalogVar = "DATABASE_URL"
				catalogURL = dbURL
			} else {
				env.Require("DUCKLAKE_CATALOG_URL")
			}
		}
		if catalogURL != "" {
			env.Value(catalogVar, catalogURL, func(raw string) (string, error) {
				lower := strings.ToLower(strings.TrimSpace(raw))
				switch {
				case strings.HasPrefix(lower, "postgres://"), strings.HasPrefix(lower, "postgresql://"), strings.HasPrefix(lower, "postgres:"):
					return raw, nil
				case strings.HasPrefix(lower, "sqlite:"):
					if strings.TrimPrefix(raw, "sqlite:") == ":memory:" {
						return "", errors.New("cannot be an in-memory SQLite database when DUCKLENS_STORAGE_MODE=ducklake; set DUCKLAKE_CATALOG_URL or use PostgreSQL")
					}
					return raw, nil
				default:
					return "", errors.New("must be a postgres://, postgresql://, or file-backed sqlite: URL for DuckLake catalog metadata")
				}
			})
		}

		cfg.DuckLakeDataPath = dataPath
		cfg.DuckLakeCatalogURL = catalogURL
		cfg.DuckLakeS3Region = strings.TrimSpace(env.String("DUCKLAKE_S3_REGION", ""))
		cfg.DuckLakeS3Endpoint = strings.TrimSpace(env.String("DUCKLAKE_S3_ENDPOINT", ""))
		cfg.DuckLakeS3URLStyle = strings.TrimSpace(env.String("DUCKLAKE_S3_URL_STYLE", ""))
		cfg.DuckLakeS3KeyID = strings.TrimSpace(env.String("DUCKLAKE_S3_ACCESS_KEY_ID", ""))
		cfg.DuckLakeS3Secret = strings.TrimSpace(env.String("DUCKLAKE_S3_SECRET_ACCESS_KEY", ""))
		if _, hasSSL := env.Lookup("DUCKLAKE_S3_USE_SSL"); hasSSL {
			v := env.Bool("DUCKLAKE_S3_USE_SSL", true)
			cfg.DuckLakeS3UseSSL = &v
		}
	}

	backend, err := duckengine.NewStorageBackend(cfg)
	if err != nil {
		// Validation errors for ducklake/mode are already recorded on env so laravel.New fails fast.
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
