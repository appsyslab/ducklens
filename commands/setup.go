package commands

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/duckengine"
)

// SetupOptions holds flags and I/O streams for the `setup` command.
type SetupOptions struct {
	Mode               string
	EnvFile            string
	AppURL             string
	Port               string
	DatabaseURL        string
	DuckLakeDataPath   string
	DuckLakeCatalogURL string
	S3Region           string
	S3Endpoint         string
	S3URLStyle         string
	S3AccessKey        string
	S3SecretKey        string
	S3UseSSL           bool
	MaxWorkspaceMB     int64
	MaxTempSize        string
	SkipMigrate        bool
	NonInteractive     bool
	Force              bool
}

// SetupCommand implements laravel.Command so `setup` appears in `./app list` and `./app help`.
type SetupCommand struct {
	opts SetupOptions
}

func (*SetupCommand) Name() string { return "setup" }
func (*SetupCommand) Description() string {
	return "Configure DuckLens storage mode (local, ducklake, or memory), generate .env, and run migrations"
}

func (s *SetupCommand) Flags(fs *flag.FlagSet) {
	bindSetupFlags(fs, &s.opts)
}

func (s *SetupCommand) Run(ctx context.Context, c *console.Console) error {
	return RunSetup(ctx, s.opts, os.Stdin, c.Stdout(), nil)
}

func bindSetupFlags(fs *flag.FlagSet, opts *SetupOptions) {
	fs.StringVar(&opts.Mode, "mode", "", "Storage backend mode: local, ducklake, or memory")
	fs.StringVar(&opts.EnvFile, "env-file", ".env", "Path to write environment configuration")
	fs.StringVar(&opts.AppURL, "app-url", "http://localhost:8002", "Application base URL")
	fs.StringVar(&opts.Port, "port", "8002", "HTTP server port")
	fs.StringVar(&opts.DatabaseURL, "database-url", "", "Application database URL (SQLite or PostgreSQL)")
	fs.StringVar(&opts.DuckLakeDataPath, "ducklake-data-path", "", "Object-store data path for DuckLake Parquet files (e.g. s3://bucket/ducklens)")
	fs.StringVar(&opts.DuckLakeCatalogURL, "ducklake-catalog-url", "", "Optional DuckLake catalog DB override (defaults to DATABASE_URL)")
	fs.StringVar(&opts.S3Region, "s3-region", "", "S3 region for DuckLake (e.g. us-east-1)")
	fs.StringVar(&opts.S3Endpoint, "s3-endpoint", "", "Optional S3-compatible endpoint (e.g. localhost:9000 for MinIO or <acct>.r2.cloudflarestorage.com)")
	fs.StringVar(&opts.S3URLStyle, "s3-url-style", "", "S3 URL style: path or vhost")
	fs.StringVar(&opts.S3AccessKey, "s3-access-key", "", "Optional S3 access key ID for DuckLake")
	fs.StringVar(&opts.S3SecretKey, "s3-secret-key", "", "Optional S3 secret access key for DuckLake")
	fs.BoolVar(&opts.S3UseSSL, "s3-use-ssl", true, "Use HTTPS for DuckLake S3 endpoint (set false for local HTTP MinIO)")
	fs.Int64Var(&opts.MaxWorkspaceMB, "max-workspace-mb", duckengine.DefaultMaxWorkspaceMB, "Per-workspace disk quota in MB (local mode)")
	fs.StringVar(&opts.MaxTempSize, "max-temp-size", duckengine.DefaultMaxTempDirSize, "DuckDB spill directory size cap (max_temp_directory_size)")
	fs.BoolVar(&opts.SkipMigrate, "skip-migrate", false, "Skip running database migrations after writing .env")
	fs.BoolVar(&opts.NonInteractive, "non-interactive", false, "Do not prompt on stdin; use flags and defaults")
	fs.BoolVar(&opts.Force, "force", false, "Overwrite existing .env without prompting")
}

// RunSetupCLI executes `./app setup ...` before full Laravel boot so setup works
// even when `.env` does not yet exist or contains incomplete ducklake settings.
func RunSetupCLI(args []string, buildAppOpts func() laravel.Options) int {
	var opts SetupOptions
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	bindSetupFlags(fs, &opts)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s setup [flags]\n\n", filepath.Base(os.Args[0]))
		fmt.Fprintln(os.Stderr, "Configure DuckLens storage backend (local | ducklake | memory), generate APP_KEY, write .env, and run migrations.")
		fmt.Fprintln(os.Stderr, "\nFlags:")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	migrateFn := func(ctx context.Context, envPath string, out io.Writer) error {
		envMap, err := godotenv.Read(envPath)
		if err != nil {
			return fmt.Errorf("reading %s for migrations: %w", envPath, err)
		}
		appOpts := buildAppOpts()
		appOpts.Env = config.NewEnv(envMap)
		app, err := laravel.New(appOpts)
		if err != nil {
			return fmt.Errorf("booting app for migrations: %w", err)
		}
		defer func() { _ = app.Close() }()
		c := console.New(nil, out, os.Stderr)
		return app.Call(ctx, c, "migrate", "--force")
	}

	if err := RunSetup(context.Background(), opts, os.Stdin, os.Stdout, migrateFn); err != nil {
		fmt.Fprintf(os.Stderr, "setup error: %v\n", err)
		return 1
	}
	return 0
}

// RunSetup performs interactive or flag-driven setup and writes the target .env file.
func RunSetup(
	ctx context.Context,
	opts SetupOptions,
	in io.Reader,
	out io.Writer,
	migrateFn func(ctx context.Context, envPath string, out io.Writer) error,
) error {
	if opts.EnvFile == "" {
		opts.EnvFile = ".env"
	}
	if opts.AppURL == "" {
		opts.AppURL = "http://localhost:8002"
	}
	if opts.Port == "" {
		opts.Port = "8002"
	}
	if opts.MaxTempSize == "" {
		opts.MaxTempSize = duckengine.DefaultMaxTempDirSize
	}

	reader := bufio.NewReader(in)
	prompt := func(label, fallback string) (string, error) {
		if opts.NonInteractive {
			return fallback, nil
		}
		if fallback != "" {
			fmt.Fprintf(out, "%s [%s]: ", label, fallback)
		} else {
			fmt.Fprintf(out, "%s: ", label)
		}
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			return fallback, nil
		}
		return trimmed, nil
	}

	// Preserve existing APP_KEY if .env already exists so encrypted secrets stay valid.
	existingKey := ""
	if existing, err := godotenv.Read(opts.EnvFile); err == nil {
		existingKey = strings.TrimSpace(existing["APP_KEY"])
		if !opts.Force && !opts.NonInteractive {
			ans, err := prompt(fmt.Sprintf("%s already exists. Overwrite? (y/N)", opts.EnvFile), "n")
			if err != nil {
				return err
			}
			if !strings.EqualFold(ans, "y") && !strings.EqualFold(ans, "yes") {
				fmt.Fprintln(out, "Setup cancelled.")
				return nil
			}
		}
	}

	if opts.Mode == "" {
		ans, err := prompt("Storage mode (local | ducklake | memory)", duckengine.StorageModeLocal)
		if err != nil {
			return err
		}
		opts.Mode = ans
	}
	mode, err := duckengine.NormalizeStorageMode(opts.Mode)
	if err != nil {
		return err
	}
	opts.Mode = mode

	switch mode {
	case duckengine.StorageModeLocal, duckengine.StorageModeMemory:
		if opts.DatabaseURL == "" {
			defaultDB := "sqlite:storage/database.sqlite"
			if mode == duckengine.StorageModeMemory {
				defaultDB = "sqlite::memory:"
			}
			val, err := prompt("Database URL", defaultDB)
			if err != nil {
				return err
			}
			opts.DatabaseURL = val
		}
	case duckengine.StorageModeDuckLake:
		if opts.DatabaseURL == "" {
			val, err := prompt("PostgreSQL DATABASE_URL (also used as DuckLake catalog by default)", "postgres://ducklens:ducklens@localhost:5432/ducklens?sslmode=disable")
			if err != nil {
				return err
			}
			opts.DatabaseURL = val
		}
		if opts.DuckLakeDataPath == "" {
			val, err := prompt("DuckLake S3 data path (e.g. s3://my-bucket/ducklens)", "")
			if err != nil {
				return err
			}
			opts.DuckLakeDataPath = val
		}
		if opts.S3Region == "" {
			val, err := prompt("S3 Region", "us-east-1")
			if err != nil {
				return err
			}
			opts.S3Region = val
		}
		if opts.S3Endpoint == "" && !opts.NonInteractive {
			val, err := prompt("Custom S3 Endpoint (blank for AWS S3, or host:port for MinIO/R2)", "")
			if err != nil {
				return err
			}
			opts.S3Endpoint = val
		}
		if opts.S3Endpoint != "" && opts.S3URLStyle == "" {
			opts.S3URLStyle = "path"
		}
		if opts.S3AccessKey == "" && !opts.NonInteractive {
			val, err := prompt("S3 Access Key ID (leave blank for IAM/credential chain)", "")
			if err != nil {
				return err
			}
			opts.S3AccessKey = val
		}
		if opts.S3AccessKey != "" && opts.S3SecretKey == "" && !opts.NonInteractive {
			val, err := prompt("S3 Secret Access Key", "")
			if err != nil {
				return err
			}
			opts.S3SecretKey = val
		}
	}

	// Validate storage configuration before writing .env.
	catalogURL := strings.TrimSpace(opts.DuckLakeCatalogURL)
	if catalogURL == "" && mode == duckengine.StorageModeDuckLake {
		catalogURL = opts.DatabaseURL
	}
	useSSL := opts.S3UseSSL
	if _, err := duckengine.NewStorageBackend(duckengine.StorageConfig{
		Mode:               mode,
		DataDir:            "storage/app/private/workspaces",
		MaxTempDirSize:     opts.MaxTempSize,
		MaxWorkspaceMB:     opts.MaxWorkspaceMB,
		MinFreeDiskMB:      duckengine.DefaultMinFreeDiskMB,
		DuckLakeCatalogURL: catalogURL,
		DuckLakeDataPath:   opts.DuckLakeDataPath,
		DuckLakeS3Region:   opts.S3Region,
		DuckLakeS3Endpoint: opts.S3Endpoint,
		DuckLakeS3URLStyle: opts.S3URLStyle,
		DuckLakeS3KeyID:    opts.S3AccessKey,
		DuckLakeS3Secret:   opts.S3SecretKey,
		DuckLakeS3UseSSL:   &useSSL,
	}); err != nil {
		return fmt.Errorf("invalid %s storage configuration: %w", mode, err)
	}

	appKey := existingKey
	if appKey == "" {
		generated, err := generateAppKey()
		if err != nil {
			return fmt.Errorf("generating APP_KEY: %w", err)
		}
		appKey = generated
	}

	envContent := renderEnvFile(opts, appKey)
	if dir := filepath.Dir(opts.EnvFile); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating directory for %s: %w", opts.EnvFile, err)
		}
	}
	if err := os.WriteFile(opts.EnvFile, []byte(envContent), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", opts.EnvFile, err)
	}
	fmt.Fprintf(out, "Wrote %s (mode=%s)\n", opts.EnvFile, mode)

	if !opts.SkipMigrate && migrateFn != nil {
		fmt.Fprintln(out, "Running database migrations...")
		if err := migrateFn(ctx, opts.EnvFile, out); err != nil {
			return fmt.Errorf("running migrations: %w", err)
		}
		fmt.Fprintln(out, "Migrations complete.")
	}

	fmt.Fprintf(out, "DuckLens is ready! Start the server with: ./app serve\n")
	return nil
}

func generateAppKey() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "base64:" + base64.StdEncoding.EncodeToString(buf), nil
}

func renderEnvFile(opts SetupOptions, appKey string) string {
	var b strings.Builder
	b.WriteString("APP_NAME=\"DuckLens\"\n")
	if opts.Mode == duckengine.StorageModeDuckLake {
		b.WriteString("APP_ENV=production\n")
		b.WriteString("APP_DEBUG=false\n")
	} else {
		b.WriteString("APP_ENV=local\n")
		b.WriteString("APP_DEBUG=true\n")
	}
	fmt.Fprintf(&b, "APP_URL=%s\n", opts.AppURL)
	fmt.Fprintf(&b, "SERVER_PORT=%s\n", opts.Port)
	fmt.Fprintf(&b, "APP_KEY=%s\n\n", appKey)

	fmt.Fprintf(&b, "DATABASE_URL=%s\n\n", opts.DatabaseURL)

	b.WriteString("SESSION_DRIVER=database\n")
	b.WriteString("CACHE_STORE=database\n")
	b.WriteString("QUEUE_CONNECTION=sync\n")
	b.WriteString("BROADCAST_CONNECTION=discard\n")
	b.WriteString("INERTIA_SSR=false\n\n")

	b.WriteString("# Pluggable Storage Backend (local | ducklake | memory)\n")
	fmt.Fprintf(&b, "DUCKLENS_STORAGE_MODE=%s\n", opts.Mode)
	b.WriteString("DUCKDB_MEMORY_LIMIT=4GB\n")
	b.WriteString("DUCKDB_TEMP_DIR=storage/framework/duckdb_tmp\n")
	fmt.Fprintf(&b, "DUCKDB_MAX_TEMP_SIZE=%s\n", opts.MaxTempSize)
	if opts.Mode == duckengine.StorageModeLocal {
		b.WriteString("DUCKDB_WORKSPACES_DIR=storage/app/private/workspaces\n")
		fmt.Fprintf(&b, "DUCKDB_MAX_WORKSPACE_MB=%d\n", opts.MaxWorkspaceMB)
		fmt.Fprintf(&b, "DUCKDB_MIN_FREE_DISK_MB=%d\n", duckengine.DefaultMinFreeDiskMB)
	}
	if opts.Mode == duckengine.StorageModeDuckLake {
		fmt.Fprintf(&b, "DUCKLAKE_DATA_PATH=%s\n", opts.DuckLakeDataPath)
		if opts.DuckLakeCatalogURL != "" {
			fmt.Fprintf(&b, "DUCKLAKE_CATALOG_URL=%s\n", opts.DuckLakeCatalogURL)
		} else {
			b.WriteString("# DUCKLAKE_CATALOG_URL defaults to DATABASE_URL when unset\nDUCKLAKE_CATALOG_URL=\n")
		}
		fmt.Fprintf(&b, "DUCKLAKE_S3_REGION=%s\n", opts.S3Region)
		fmt.Fprintf(&b, "DUCKLAKE_S3_ENDPOINT=%s\n", opts.S3Endpoint)
		fmt.Fprintf(&b, "DUCKLAKE_S3_URL_STYLE=%s\n", opts.S3URLStyle)
		fmt.Fprintf(&b, "DUCKLAKE_S3_ACCESS_KEY_ID=%s\n", opts.S3AccessKey)
		fmt.Fprintf(&b, "DUCKLAKE_S3_SECRET_ACCESS_KEY=%s\n", opts.S3SecretKey)
		fmt.Fprintf(&b, "DUCKLAKE_S3_USE_SSL=%t\n", opts.S3UseSSL)
	}

	b.WriteString("\n# Observability & Python Kernel\n")
	b.WriteString("OTEL_SDK_DISABLED=true\n")
	b.WriteString("OTEL_SERVICE_NAME=ducklens\n")
	b.WriteString("LOG_CHANNEL=stderr\n")
	b.WriteString("LOG_LEVEL=info\n")
	b.WriteString("LOG_FORMAT=text\n")
	b.WriteString("DUCKLENS_SLOW_QUERY_MS=250\n")
	b.WriteString("DUCKLENS_ENABLE_PYTHON=true\n")

	return b.String()
}
