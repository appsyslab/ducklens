package duckengine

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// Compile-time v1 contract checks for duckengine extension seams.
var (
	_ StorageBackend        = (*LocalStorageBackend)(nil)
	_ SandboxPolicyProvider = (*LocalStorageBackend)(nil)
	_ StorageBackend        = (*MemoryStorageBackend)(nil)

	_ func(string, StorageBackendFactory)   = RegisterStorageBackend
	_ func() []string                       = RegisteredStorageModes
	_ func(string) (string, error)          = NormalizeStorageMode
	_ func(StorageConfig) (StorageBackend, error) = NewStorageBackend

	_ func(time.Duration) *Engine = New
	_ func(Options) *Engine       = NewWithOptions

	_ func(*Engine) error                                          = (*Engine).Close
	_ func(*Engine, int64)                                         = (*Engine).InvalidateWorkspace
	_ func(*Engine) SessionPoolStats                               = (*Engine).PoolStats
	_ func(*Engine) string                                         = (*Engine).StorageMode
	_ func(*Engine, int64) (StorageStats, error)                   = (*Engine).StorageStats
	_ func(*Engine, context.Context, int64) (StorageStats, error)  = (*Engine).CompactWorkspace
	_ func(*Engine, context.Context, int64) (StorageStats, error)  = (*Engine).ResetWorkspace
	_ func(*Engine, int64) error                                   = (*Engine).DeleteWorkspaceStorage
	_ func(*Engine, int64, string) bool                            = (*Engine).CancelQuery
)

func TestV1DuckEngineContractConstantsAndStructs(t *testing.T) {
	if StorageModeLocal != "local" {
		t.Fatalf("StorageModeLocal changed: got %q, want %q", StorageModeLocal, "local")
	}
	if StorageModeMemory != "memory" {
		t.Fatalf("StorageModeMemory changed: got %q, want %q", StorageModeMemory, "memory")
	}
	if DefaultMaxTempDirSize == "" || DefaultMaxWorkspaceMB <= 0 || DefaultMinFreeDiskMB <= 0 {
		t.Fatalf("unexpected default storage constants: temp=%q wsMB=%d minFreeMB=%d",
			DefaultMaxTempDirSize, DefaultMaxWorkspaceMB, DefaultMinFreeDiskMB)
	}

	// Ensure keyed struct literals for v1 config/options/policy structs stay valid.
	cfg := StorageConfig{
		Mode:           StorageModeMemory,
		DataDir:        "",
		MaxTempDirSize: DefaultMaxTempDirSize,
		MaxWorkspaceMB: DefaultMaxWorkspaceMB,
		MinFreeDiskMB:  DefaultMinFreeDiskMB,
		Extra:          map[string]any{},
	}
	backend, err := NewStorageBackend(cfg)
	if err != nil {
		t.Fatalf("NewStorageBackend(memory): %v", err)
	}

	eng := NewWithOptions(Options{
		QueryTimeout:       10 * time.Second,
		MemoryLimit:        "256MB",
		TempDir:            t.TempDir(),
		MaxTempDirSize:     DefaultMaxTempDirSize,
		Storage:            backend,
		Telemetry:          nil,
		SandboxEnabled:     false,
		AllowedDirs:        nil,
		SessionIdleTTL:     time.Minute,
		MaxPooledSessions:  4,
		DisableSessionPool: false,
	})
	defer func() { _ = eng.Close() }()

	if eng.StorageMode() != StorageModeMemory {
		t.Fatalf("StorageMode() = %q, want %q", eng.StorageMode(), StorageModeMemory)
	}

	// Ensure StorageSandboxPolicy field names and Attach signature stay compatible.
	_ = StorageSandboxPolicy{
		AllowedDirs:         []string{},
		NeedsExternalAccess: false,
	}
	var _ func(StorageBackend, context.Context, *sql.Conn, *Engine, int64) error = StorageBackend.Attach
}
