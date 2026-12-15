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

	"github.com/appsyslab/ducklens/duckengine"
)

// SetupOptions holds flags and I/O streams for the OSS `setup` command.
type SetupOptions struct {
	Mode           string
	EnvFile        string
	AppURL         string
	Port           string
	DatabaseURL    string
	MaxWorkspaceMB int64
	MaxTempSize    string
	SkipMigrate    bool
	NonInteractive bool
	Force          bool
}

// SetupCommand implements laravel.Command so `setup` appears in `./app list` and `./app help`.
type SetupCommand struct {
	opts SetupOptions
}

func (*SetupCommand) Name() string { return "setup" }
func (*SetupCommand) Description() string {
	return "Configure DuckLens local storage mode (local or memory), generate .env, and run migrations"
}

func (s *SetupCommand) Flags(fs *flag.FlagSet) {
	bindSetupFlags(fs, &s.opts)
}

func (s *SetupCommand) Run(ctx context.Context, c *console.Console) error {
	return RunSetup(ctx, s.opts, os.Stdin, c.Stdout(), nil)
}

func bindSetupFlags(fs *flag.FlagSet, opts *SetupOptions) {
	fs.StringVar(&opts.Mode, "mode", "", "Storage backend mode: local or memory")
	fs.StringVar(&opts.EnvFile, "env-file", ".env", "Path to write environment configuration")
	fs.StringVar(&opts.AppURL, "app-url", "http://localhost:8002", "Application base URL")
	fs.StringVar(&opts.Port, "port", "8002", "HTTP server port")
	fs.StringVar(&opts.DatabaseURL, "database-url", "", "Application database URL (default sqlite:storage/database.sqlite)")
	fs.Int64Var(&opts.MaxWorkspaceMB, "max-workspace-mb", duckengine.DefaultMaxWorkspaceMB, "Per-workspace disk quota in MB (local mode)")
	fs.StringVar(&opts.MaxTempSize, "max-temp-size", duckengine.DefaultMaxTempDirSize, "DuckDB spill directory size cap (max_temp_directory_size)")
	fs.BoolVar(&opts.SkipMigrate, "skip-migrate", false, "Skip running database migrations after writing .env")
	fs.BoolVar(&opts.NonInteractive, "non-interactive", false, "Do not prompt on stdin; use flags and defaults")
	fs.BoolVar(&opts.Force, "force", false, "Overwrite existing .env without prompting")
}

// RunSetupCLI executes `./app setup ...` before full Laravel boot so setup works
// even when `.env` does not yet exist.
func RunSetupCLI(args []string, buildAppOpts func() laravel.Options) int {
	var opts SetupOptions
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	bindSetupFlags(fs, &opts)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s setup [flags]\n\n", filepath.Base(os.Args[0]))
		fmt.Fprintln(os.Stderr, "Configure DuckLens local storage backend (local | memory), generate APP_KEY, write .env, and run migrations.")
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
		ans, err := prompt("Storage mode (local | memory)", duckengine.StorageModeLocal)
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

	if _, err := duckengine.NewStorageBackend(duckengine.StorageConfig{
		Mode:           mode,
		DataDir:        "storage/app/private/workspaces",
		MaxTempDirSize: opts.MaxTempSize,
		MaxWorkspaceMB: opts.MaxWorkspaceMB,
		MinFreeDiskMB:  duckengine.DefaultMinFreeDiskMB,
	}); err != nil {
		return fmt.Errorf("invalid %s storage configuration: %w", mode, err)
	}

	appKey := existingKey
	if appKey == "" {
		generated, err := GenerateAppKey()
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

// GenerateAppKey generates a 32-byte random base64 APP_KEY compatible with Laravel Go.
func GenerateAppKey() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "base64:" + base64.StdEncoding.EncodeToString(buf), nil
}

func renderEnvFile(opts SetupOptions, appKey string) string {
	var b strings.Builder
	b.WriteString("APP_NAME=\"DuckLens\"\n")
	b.WriteString("APP_ENV=local\n")
	b.WriteString("APP_DEBUG=true\n")
	fmt.Fprintf(&b, "APP_URL=%s\n", opts.AppURL)
	b.WriteString("DUCKLENS_MODE=local\n")
	b.WriteString("SERVER_HOST=127.0.0.1\n")
	fmt.Fprintf(&b, "SERVER_PORT=%s\n", opts.Port)
	fmt.Fprintf(&b, "APP_KEY=%s\n\n", appKey)

	fmt.Fprintf(&b, "DATABASE_URL=%s\n\n", opts.DatabaseURL)

	b.WriteString("SESSION_DRIVER=database\n")
	b.WriteString("CACHE_STORE=database\n")
	b.WriteString("QUEUE_CONNECTION=sync\n")
	b.WriteString("BROADCAST_CONNECTION=discard\n")
	b.WriteString("INERTIA_SSR=false\n\n")

	b.WriteString("# Storage Backend (local | memory)\n")
	fmt.Fprintf(&b, "DUCKLENS_STORAGE_MODE=%s\n", opts.Mode)
	b.WriteString("DUCKDB_MEMORY_LIMIT=4GB\n")
	b.WriteString("DUCKDB_TEMP_DIR=storage/framework/duckdb_tmp\n")
	fmt.Fprintf(&b, "DUCKDB_MAX_TEMP_SIZE=%s\n", opts.MaxTempSize)
	if opts.Mode == duckengine.StorageModeLocal {
		b.WriteString("DUCKDB_WORKSPACES_DIR=storage/app/private/workspaces\n")
		fmt.Fprintf(&b, "DUCKDB_MAX_WORKSPACE_MB=%d\n", opts.MaxWorkspaceMB)
		fmt.Fprintf(&b, "DUCKDB_MIN_FREE_DISK_MB=%d\n", duckengine.DefaultMinFreeDiskMB)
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
