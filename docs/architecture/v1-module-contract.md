# DuckLens v1 Go Module API Contract

**Module:** `github.com/appsyslab/ducklens`  
**Status:** Stable (v1 contract)  
**Last Updated:** 2026-12-20

This document defines the public Go module API contract for downstream applications, enterprise distributions, and community storage/catalog extensions that import `github.com/appsyslab/ducklens`.

---

## 1. Versioning & Stability Policy

DuckLens follows **Semantic Versioning** (`vMAJOR.MINOR.PATCH`) driven by Conventional Commits on `main`:

- **Patch (`vX.Y.Z+1`):** Bug fixes, performance improvements, and internal refactors. No breaking changes to exported v1 symbols.
- **Minor (`vX.Y+1.0`):** Backward-compatible features, new optional interfaces, new struct fields with safe zero values, and new helpers. Downstream Go modules upgrade cleanly via `go get`.
- **Major (`vX+1.0.0`):** Breaking changes to any exported symbol listed in the **Stable v1 Surface** below (removing symbols, changing parameter/return types, altering interface method sets, or changing documented behavioral invariants).

### Stability Tiers

| Tier | Packages / Symbols | Guarantee |
| :--- | :--- | :--- |
| **Stable (v1)** | Symbols listed in Section 2 (`duckengine`, `services`, `bootstrap`, `models`, `commands`) | Protected by compile-time contract tests. No breaking changes within a major version series. |
| **Extensible Structs** | `duckengine.Options`, `duckengine.StorageConfig`, `duckengine.StorageStats`, `services.Services`, `services.SecurityPolicy`, `commands.SetupOptions` | Existing fields and types remain stable. New fields may be added with backward-compatible zero-value defaults; callers **should use keyed struct literals**. |
| **Internal / Unstable** | Unexported helpers, HTTP handlers under `handlers/`, database migrations, and internal DuckDB session pool mechanics | May change in any minor or patch release without notice. |

### Deprecation Policy

1. Deprecated v1 symbols are marked with a standard Go `// Deprecated: ...` doc comment naming the replacement and migration path.
2. Deprecated symbols remain functional and compile-compatible for at least **two minor releases** (or the next major release, whichever comes later).
3. Removal of a deprecated v1 symbol requires a major version bump (`BREAKING CHANGE:` commit footer).

### Interface Evolution Rule

Existing required methods on `duckengine.StorageBackend` will **not** be added or modified within a major version. New optional capabilities are introduced as separate opt-in interfaces (following the `duckengine.SandboxPolicyProvider` pattern) so existing connectors continue to compile unchanged.

---

## 2. Stable v1 Extension Surface

### 2.1 `github.com/appsyslab/ducklens/duckengine`

#### Storage Backend Interfaces & Types

```go
const (
    StorageModeLocal  = "local"
    StorageModeMemory = "memory"

    DefaultMaxTempDirSize = "2GB"
    DefaultMaxWorkspaceMB = int64(1024)
    DefaultMinFreeDiskMB  = int64(512)
)

type StorageConfig struct {
    Mode           string
    DataDir        string
    MaxTempDirSize string
    MaxWorkspaceMB int64
    MinFreeDiskMB  int64
    Extra          map[string]any
}

type StorageStats struct {
    Mode             string `json:"mode"`
    WorkspaceID      int64  `json:"workspace_id"`
    UsedBytes        int64  `json:"used_bytes"`
    QuotaBytes       int64  `json:"quota_bytes"`
    FreeDiskBytes    int64  `json:"free_disk_bytes"`
    MinFreeDiskBytes int64  `json:"min_free_disk_bytes"`
    CanCompact       bool   `json:"can_compact"`
    CanReset         bool   `json:"can_reset"`
    Location         string `json:"location"`
}

type StorageSandboxPolicy struct {
    AllowedDirs         []string
    NeedsExternalAccess bool
}

type SandboxPolicyProvider interface {
    SandboxPolicy() StorageSandboxPolicy
}

type StorageBackend interface {
    Mode() string
    Validate() error
    PrepareSession(workspaceID int64) (release func(), err error)
    Attach(ctx context.Context, conn *sql.Conn, e *Engine, workspaceID int64) error
    Stats(workspaceID int64) (StorageStats, error)
    Compact(ctx context.Context, e *Engine, workspaceID int64) (StorageStats, error)
    Reset(ctx context.Context, workspaceID int64) (StorageStats, error)
    DeleteWorkspace(workspaceID int64) error
}

type StorageBackendFactory func(cfg StorageConfig) (StorageBackend, error)
```

#### Behavioral Invariants for `StorageBackend`

- `Mode()`: Returns the canonical lowercase mode identifier (e.g., `"local"`, `"memory"`, or a custom connector name).
- `Validate()`: Called by `NewStorageBackend` before returning the backend. Fail fast on invalid paths, missing credentials, or unsupported config.
- `PrepareSession(workspaceID)`: Checks quotas/guardrails and acquires any per-workspace lock needed for the session lifetime. If `err == nil`, the returned `release` function MUST be non-nil and safe to call once when the session closes. If `err != nil`, no lock may remain held.
- `Attach(ctx, conn, e, workspaceID)`: Attaches the workspace catalog onto the open DuckDB `*sql.Conn` and switches the active catalog (e.g., `USE ws`). Must honor `ctx` cancellation.
- `Stats(workspaceID)`: Safe to call concurrently; returns current usage, limits, and maintenance capability flags (`CanCompact`, `CanReset`).
- `Compact` / `Reset` / `DeleteWorkspace`: Serialized safely against concurrent sessions for the same `workspaceID`. Backends that do not support compaction or reset return a descriptive error and set `CanCompact: false` / `CanReset: false`.
- `SandboxPolicyProvider` *(optional)*: When DuckDB session sandboxing is enabled (`DUCKLENS_MODE=shared` or `DUCKLENS_ALLOWED_DIRS` is set), backends implementing `SandboxPolicy()` declare local directories to allowlist (`AllowedDirs`) and whether remote network/object-store access is required (`NeedsExternalAccess`).

#### Built-In Backends & Registry Functions

```go
var _ StorageBackend        = (*LocalStorageBackend)(nil)
var _ SandboxPolicyProvider = (*LocalStorageBackend)(nil)
var _ StorageBackend        = (*MemoryStorageBackend)(nil)

func RegisterStorageBackend(mode string, factory StorageBackendFactory)
func RegisteredStorageModes() []string
func NormalizeStorageMode(raw string) (string, error)
func NewStorageBackend(cfg StorageConfig) (StorageBackend, error)
```

#### Engine & Session Types

```go
type Options struct {
    QueryTimeout       time.Duration
    MemoryLimit        string
    TempDir            string
    MaxTempDirSize     string
    Storage            StorageBackend
    Telemetry          *telemetry.Recorder
    SandboxEnabled     bool
    AllowedDirs        []string
    SessionIdleTTL     time.Duration
    MaxPooledSessions  int
    DisableSessionPool bool
}

func New(timeout time.Duration) *Engine
func NewWithOptions(opts Options) *Engine

func (e *Engine) Close() error
func (e *Engine) InvalidateWorkspace(workspaceID int64)
func (e *Engine) PoolStats() SessionPoolStats
func (e *Engine) StorageMode() string
func (e *Engine) StorageStats(workspaceID int64) (StorageStats, error)
func (e *Engine) CompactWorkspace(ctx context.Context, workspaceID int64) (StorageStats, error)
func (e *Engine) ResetWorkspace(ctx context.Context, workspaceID int64) (StorageStats, error)
func (e *Engine) DeleteWorkspaceStorage(workspaceID int64) error
func (e *Engine) CancelQuery(userID int64, queryID string) bool
```

Core session and result DTOs: `SessionContext`, `SourceSpec`, `SourceOptions`, `S3SecretSpec`, `UCSpec`, `QueryResult`, `ColumnInfo`, `SourceWarning`.

---

### 2.2 `github.com/appsyslab/ducklens/services`

```go
const (
    ModeLocal  = "local"
    ModeShared = "shared"
)

type SecurityPolicy struct {
    Mode                string
    BindHost            string
    AllowedDirs         []string
    PythonEnabled       bool
    AdminEmails         []string
    RegistrationEnabled bool
}

func (p SecurityPolicy) IsLoopbackBind() bool
func (p SecurityPolicy) IsSharedMode() bool
func (p SecurityPolicy) IsAdmin(email string) bool
func (p SecurityPolicy) IsLocalPathAllowed(rawPath string) bool

type Services struct {
    DuckDB    *duckengine.Engine
    PyKernel  *pykernel.Manager
    Telemetry *telemetry.Recorder
    Security  SecurityPolicy
}

func (s *Services) Close() error

type StorageEnvParser func(env *config.Env, cfg *duckengine.StorageConfig)

func NormalizeMode(raw string) (string, error)
func IsLoopbackHost(host string) bool
func ApplyLocalBindDefault()
func New(env *config.Env, app *laravel.App) Services
func From(ctx context.Context) *Services
func RegisterStorageEnvParser(mode string, parser StorageEnvParser)
```

`RegisterStorageEnvParser` lets external storage backends parse and validate environment variables during `services.New` before `duckengine.NewStorageBackend(cfg)` is called, storing backend-specific settings inside `cfg.Extra`.

---

### 2.3 `github.com/appsyslab/ducklens/bootstrap`

```go
func Options(packages ...laravel.Package) laravel.Options
func RegisterSharedProps(fn func(r *web.Request) (inertia.Props, error))
```

- `Options(packages...)` returns the complete `laravel.Options` configuration wired with OSS routes, middleware, migrations, commands, embedded assets, and `services.New`, allowing downstream binaries to attach additional `laravel.Package` extensions.
- `RegisterSharedProps(fn)` registers a hook whose returned `inertia.Props` are merged into every Inertia page response. Calling it with `nil` is a safe no-op.

---

### 2.4 `github.com/appsyslab/ducklens/models`

```go
type User struct {
    ID              int64      `json:"id"`
    Name            string     `json:"name"`
    Email           string     `json:"email"`
    EmailVerifiedAt *time.Time `json:"email_verified_at"`
    Password        string     `json:"-"`
    RememberToken   *string    `json:"-"`
    CreatedAt       time.Time  `json:"created_at"`
    UpdatedAt       time.Time  `json:"updated_at"`
}

func CurrentUser(ctx context.Context) *User
```

`CurrentUser(ctx)` returns the authenticated `*models.User` for the request context, or `nil` if unauthenticated.

---

### 2.5 `github.com/appsyslab/ducklens/commands`

```go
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

type SetupCommand struct { /* implements laravel.Command */ }

func RunSetupCLI(args []string, buildAppOpts func() laravel.Options) int
func RunSetup(
    ctx context.Context,
    opts SetupOptions,
    in io.Reader,
    out io.Writer,
    migrateFn func(ctx context.Context, envPath string, out io.Writer) error,
) error
func GenerateAppKey() (string, error)
```

`RunSetupCLI` runs before full framework boot so setup succeeds even when `.env` does not yet exist. It returns standard process exit codes (`0` on success/help, `1` on runtime error, `2` on invalid flags).

---

## 3. Contract Verification

Compile-time signature and interface compliance tests live in:

- `duckengine/contract_api_test.go` — verifies `duckengine` storage interfaces, constants, built-in backend compliance, and `Engine` methods.
- `bootstrap/contract_api_test.go` — verifies `bootstrap`, `services`, `models`, and `commands` exported signatures.

Any accidental breaking change to the v1 contract will fail `go test ./...` immediately at compile time.

---

## 4. Related Guides

- [Building Community Connectors](../guides/community-connectors.md)
- [Connector Template Example](../../examples/connector-template/README.md)
