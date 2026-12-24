package bootstrap

import (
	"context"
	"io"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/commands"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/services"
)

// Compile-time v1 contract checks for bootstrap, services, models, and commands seams.
var (
	_ func(...laravel.Package) laravel.Options            = Options
	_ func(func(r *web.Request) (inertia.Props, error))   = RegisterSharedProps

	_ func(string) (string, error)                        = services.NormalizeMode
	_ func(string) bool                                   = services.IsLoopbackHost
	_ func()                                              = services.ApplyLocalBindDefault
	_ func(*config.Env, *laravel.App) services.Services   = services.New
	_ func(context.Context) *services.Services            = services.From
	_ func(string, services.StorageEnvParser)             = services.RegisterStorageEnvParser

	_ func(context.Context) *models.User                  = models.CurrentUser

	_ func([]string, func() laravel.Options) int = commands.RunSetupCLI
	_ func(context.Context, commands.SetupOptions, io.Reader, io.Writer, func(context.Context, string, io.Writer) error) error = commands.RunSetup
	_ func() (string, error) = commands.GenerateAppKey
)

func TestV1BootstrapAndServicesContract(t *testing.T) {
	if services.ModeLocal != "local" || services.ModeShared != "shared" {
		t.Fatalf("unexpected services mode constants: local=%q shared=%q", services.ModeLocal, services.ModeShared)
	}

	// Ensure SecurityPolicy fields and methods stay backward-compatible.
	sp := services.SecurityPolicy{
		Mode:                services.ModeLocal,
		BindHost:            "127.0.0.1",
		AllowedDirs:         nil,
		PythonEnabled:       true,
		AdminEmails:         nil,
		RegistrationEnabled: true,
	}
	if !sp.IsLoopbackBind() || sp.IsSharedMode() {
		t.Fatalf("unexpected SecurityPolicy behavior: %+v", sp)
	}

	// Ensure StorageEnvParser signature stays compatible with duckengine.StorageConfig.
	var parser services.StorageEnvParser = func(_ *config.Env, cfg *duckengine.StorageConfig) {
		if cfg.Extra == nil {
			cfg.Extra = map[string]any{}
		}
	}
	parser(config.NewEnv(map[string]string{}), &duckengine.StorageConfig{})

	// Ensure RegisterSharedProps accepts nil safely.
	RegisterSharedProps(nil)

	// Ensure Options compiles and returns a usable struct.
	opts := Options()
	if opts.Routes.Health == "" {
		t.Fatal("expected non-empty health route in bootstrap.Options()")
	}

	// Ensure SetupCommand implements laravel.Command.
	var _ laravel.Command = (*commands.SetupCommand)(nil)
}
