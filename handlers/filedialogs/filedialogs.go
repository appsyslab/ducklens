package filedialogs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/services"
)

const (
	ModeFile   = "file"
	ModeFolder = "folder"
)

// CommandResult captures stdout, stderr, and exit code from a subprocess.
type CommandResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// CommandRunner abstracts subprocess lookup and execution for deterministic testing.
type CommandRunner interface {
	LookPath(file string) (string, error)
	Run(ctx context.Context, name string, args ...string) (CommandResult, error)
}

// EnvLookup abstracts environment variable lookup for deterministic testing.
type EnvLookup func(string) string

// PickerResult is returned by OS-specific native file/folder pickers.
type PickerResult struct {
	Path      string
	Cancelled bool
	Mode      string
}

// UnsupportedError indicates that native dialog picking is unavailable on the
// current OS or session (e.g. headless Linux) and the UI should fall back to
// the built-in directory browser.
type UnsupportedError struct {
	Message string
}

func (e *UnsupportedError) Error() string {
	return e.Message
}

// PickerFunc executes a native file/folder picker for the given mode.
type PickerFunc func(ctx context.Context, mode string) (PickerResult, error)

type execRunner struct{}

func (execRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (execRunner) Run(ctx context.Context, name string, args ...string) (CommandResult, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	return CommandResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
	}, err
}

var (
	pickerMu      sync.RWMutex
	defaultRunner CommandRunner = execRunner{}
	defaultEnv    EnvLookup     = os.Getenv
	customPicker  PickerFunc
)

// SetPickerForTest overrides the active picker function and returns a restore
// callback. Intended for unit and feature tests.
func SetPickerForTest(fn PickerFunc) func() {
	pickerMu.Lock()
	prev := customPicker
	customPicker = fn
	pickerMu.Unlock()
	return func() {
		pickerMu.Lock()
		customPicker = prev
		pickerMu.Unlock()
	}
}

func runActivePicker(ctx context.Context, mode string) (PickerResult, error) {
	pickerMu.RLock()
	override := customPicker
	runner := defaultRunner
	getenv := defaultEnv
	pickerMu.RUnlock()

	if override != nil {
		return override(ctx, mode)
	}
	return pickNative(ctx, mode, runner, getenv)
}

type pickRequest struct {
	Mode string `json:"mode"`
}

// Store handles POST /local-files/pick.
// Accepts an optional JSON body {"mode": "file" | "folder"} (defaults to "file").
func Store(r *web.Request) *web.Response {
	mode := ModeFile
	if r.Body != nil {
		var req pickRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return web.JSON(map[string]any{
				"error": "Invalid JSON request body.",
			}).WithStatus(http.StatusUnprocessableEntity)
		}
		if trimmed := strings.ToLower(strings.TrimSpace(req.Mode)); trimmed != "" {
			mode = trimmed
		}
	}

	if mode != ModeFile && mode != ModeFolder {
		return web.JSON(map[string]any{
			"error": `Invalid picker mode. Expected "file" or "folder".`,
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	res, err := runActivePicker(r, mode)
	if err != nil {
		var unsupported *UnsupportedError
		if errors.As(err, &unsupported) {
			return web.JSON(map[string]any{
				"error":    unsupported.Message,
				"fallback": "browse",
			}).WithStatus(http.StatusNotImplemented)
		}
		return web.JSON(map[string]any{
			"error": err.Error(),
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	if res.Cancelled || strings.TrimSpace(res.Path) == "" {
		return web.JSON(map[string]any{
			"cancelled": true,
			"path":      "",
			"mode":      mode,
		})
	}

	selected := strings.TrimSpace(res.Path)
	if svc := services.From(r); svc != nil && !isPathAllowedWithSymlinks(svc.Security, selected) {
		return web.JSON(map[string]any{
			"error": "Selected path is outside the allowed directories configured in DUCKLENS_ALLOWED_DIRS.",
		}).WithStatus(http.StatusForbidden)
	}

	return web.JSON(map[string]any{
		"cancelled": false,
		"path":      selected,
		"mode":      mode,
	})
}

type browseRequest struct {
	Path string `json:"path"`
}

// BrowseEntry represents a subdirectory or supported data file returned by POST /local-files/browse.
type BrowseEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Size  int64  `json:"size,omitempty"`
}

// Browse handles POST /local-files/browse for headless or minimal environments
// without native OS file dialogs.
func Browse(r *web.Request) *web.Response {
	svc := services.From(r)
	var sec services.SecurityPolicy
	if svc != nil {
		sec = svc.Security
	}

	// Safe gating: when DUCKLENS_ALLOWED_DIRS is empty, only permit loopback
	// requests so remote/headless multi-tenant deployments never expose container
	// filesystems.
	if len(sec.AllowedDirs) == 0 && !isLoopbackRequest(r.Request) {
		return web.JSON(map[string]any{
			"error": "Local directory browsing is restricted to loopback connections unless DUCKLENS_ALLOWED_DIRS is configured.",
		}).WithStatus(http.StatusForbidden)
	}

	var req browseRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return web.JSON(map[string]any{
				"error": "Invalid JSON request body.",
			}).WithStatus(http.StatusUnprocessableEntity)
		}
	}

	target := strings.TrimSpace(req.Path)
	if target == "" {
		if len(sec.AllowedDirs) > 0 {
			target = sec.AllowedDirs[0]
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			target = home
		} else if wd, err := os.Getwd(); err == nil {
			target = wd
		}
	}

	absTarget, err := filepath.Abs(target)
	if err != nil {
		return web.JSON(map[string]any{
			"error": "Invalid directory path.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}
	absTarget = filepath.Clean(absTarget)

	if len(sec.AllowedDirs) > 0 && !isPathAllowedWithSymlinks(sec, absTarget) {
		return web.JSON(map[string]any{
			"error": "This directory is outside the allowed directories configured in DUCKLENS_ALLOWED_DIRS.",
		}).WithStatus(http.StatusForbidden)
	}

	resolvedTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		if os.IsNotExist(err) {
			return web.JSON(map[string]any{
				"error": "Directory does not exist.",
			}).WithStatus(http.StatusNotFound)
		}
		return web.JSON(map[string]any{
			"error": "Could not access directory.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	if len(sec.AllowedDirs) > 0 && !isPathAllowedWithSymlinks(sec, resolvedTarget) {
		return web.JSON(map[string]any{
			"error": "This directory resolves outside the allowed directories configured in DUCKLENS_ALLOWED_DIRS.",
		}).WithStatus(http.StatusForbidden)
	}

	info, err := os.Stat(resolvedTarget)
	if err != nil || !info.IsDir() {
		return web.JSON(map[string]any{
			"error": "Path is not a readable directory.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	dirEntries, err := os.ReadDir(resolvedTarget)
	if err != nil {
		return web.JSON(map[string]any{
			"error": "Could not read directory contents.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	entries := make([]BrowseEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}

		fullPath := filepath.Join(absTarget, name)
		isDir := de.IsDir()
		var size int64

		// Resolve symlinks to prevent traversal outside AllowedDirs and to
		// classify symlinked directories/files accurately.
		if de.Type()&os.ModeSymlink != 0 {
			realEntry, err := filepath.EvalSymlinks(fullPath)
			if err != nil {
				continue
			}
			if len(sec.AllowedDirs) > 0 && !isPathAllowedWithSymlinks(sec, realEntry) {
				continue
			}
			fi, err := os.Stat(realEntry)
			if err != nil {
				continue
			}
			isDir = fi.IsDir()
			size = fi.Size()
		} else if !isDir {
			if fi, err := de.Info(); err == nil {
				size = fi.Size()
			}
		}

		if !isDir && !isSupportedDataFile(name) {
			continue
		}

		entries = append(entries, BrowseEntry{
			Name:  name,
			Path:  fullPath,
			IsDir: isDir,
			Size:  size,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	parent := filepath.Dir(absTarget)
	if parent == absTarget || (len(sec.AllowedDirs) > 0 && !isPathAllowedWithSymlinks(sec, parent)) {
		parent = ""
	}

	resp := map[string]any{
		"path":    absTarget,
		"parent":  parent,
		"entries": entries,
	}
	if len(sec.AllowedDirs) > 0 {
		resp["allowed_dirs"] = sec.AllowedDirs
	}

	return web.JSON(resp)
}

func isSupportedDataFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".parquet") ||
		strings.HasSuffix(lower, ".csv") ||
		strings.HasSuffix(lower, ".tsv") ||
		strings.HasSuffix(lower, ".csv.gz")
}

// isPathAllowedWithSymlinks checks whether target (and its symlink-resolved
// path, when it exists) is allowed under sec.AllowedDirs. It also resolves
// symlinks in AllowedDirs so macOS paths like /var -> /private/var match.
func isPathAllowedWithSymlinks(sec services.SecurityPolicy, target string) bool {
	if len(sec.AllowedDirs) == 0 {
		return true
	}

	resolvedDirs := make([]string, 0, len(sec.AllowedDirs))
	for _, d := range sec.AllowedDirs {
		if rd, err := filepath.EvalSymlinks(d); err == nil {
			resolvedDirs = append(resolvedDirs, rd)
		}
	}
	resolvedPolicy := services.SecurityPolicy{AllowedDirs: resolvedDirs}

	checkCandidate := func(candidate string) bool {
		if sec.IsLocalPathAllowed(candidate) {
			return true
		}
		return len(resolvedDirs) > 0 && resolvedPolicy.IsLocalPathAllowed(candidate)
	}

	// If target exists on disk, its symlink-resolved path MUST be allowed so a
	// symlink inside an allowed directory cannot escape outside AllowedDirs.
	if rt, err := filepath.EvalSymlinks(target); err == nil {
		return checkCandidate(rt)
	}

	return checkCandidate(target)
}

func isLoopbackRequest(req *http.Request) bool {
	if req == nil {
		return false
	}
	if !isLoopbackAddr(req.RemoteAddr) {
		return false
	}
	// If behind a reverse proxy, ensure the forwarded client IP is also loopback.
	if xff := strings.TrimSpace(req.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if !isLoopbackAddr(first) {
			return false
		}
	}
	return true
}

func isLoopbackAddr(addr string) bool {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return false
	}
	host := raw
	if h, _, err := net.SplitHostPort(raw); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
