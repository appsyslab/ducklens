package filedialogs

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/appsyslab/ducklens/services"
)

type mockRunner struct {
	bins    map[string]string
	runFunc func(ctx context.Context, name string, args ...string) (CommandResult, error)
	calls   []struct {
		name string
		args []string
	}
}

func (m *mockRunner) LookPath(file string) (string, error) {
	if p, ok := m.bins[file]; ok {
		return p, nil
	}
	return "", errors.New("executable file not found in $PATH")
}

func (m *mockRunner) Run(ctx context.Context, name string, args ...string) (CommandResult, error) {
	m.calls = append(m.calls, struct {
		name string
		args []string
	}{name: name, args: append([]string(nil), args...)})
	if m.runFunc != nil {
		return m.runFunc(ctx, name, args...)
	}
	return CommandResult{}, nil
}

func TestPickDarwin(t *testing.T) {
	t.Run("file mode omits UTI filter and returns path", func(t *testing.T) {
		r := &mockRunner{
			runFunc: func(_ context.Context, name string, args ...string) (CommandResult, error) {
				if name != "osascript" {
					t.Fatalf("expected osascript, got %q", name)
				}
				joined := strings.Join(args, " ")
				if !strings.Contains(joined, "choose file") {
					t.Fatalf("expected choose file script, got %q", joined)
				}
				if strings.Contains(joined, "of type") {
					t.Fatalf("macOS picker must not include UTI 'of type' filter: %q", joined)
				}
				return CommandResult{Stdout: "/tmp/sales.parquet\n"}, nil
			},
		}
		res, err := pickDarwin(context.Background(), ModeFile, r)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Cancelled || res.Path != "/tmp/sales.parquet" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("folder mode trims trailing slash", func(t *testing.T) {
		r := &mockRunner{
			runFunc: func(_ context.Context, _ string, args ...string) (CommandResult, error) {
				if !strings.Contains(strings.Join(args, " "), "choose folder") {
					t.Fatalf("expected choose folder script, got %v", args)
				}
				return CommandResult{Stdout: "/Users/alice/datasets/\n"}, nil
			},
		}
		res, err := pickDarwin(context.Background(), ModeFolder, r)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Cancelled || res.Path != "/Users/alice/datasets" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("cancel maps to cancelled result", func(t *testing.T) {
		r := &mockRunner{
			runFunc: func(_ context.Context, _ string, _ ...string) (CommandResult, error) {
				return CommandResult{Stderr: "execution error: User canceled. (-128)", ExitCode: 1}, errors.New("exit 1")
			},
		}
		res, err := pickDarwin(context.Background(), ModeFile, r)
		if err != nil {
			t.Fatalf("expected nil error on cancel, got %v", err)
		}
		if !res.Cancelled || res.Path != "" {
			t.Fatalf("expected cancelled result, got %+v", res)
		}
	})

	t.Run("non-cancel error surfaces error", func(t *testing.T) {
		r := &mockRunner{
			runFunc: func(_ context.Context, _ string, _ ...string) (CommandResult, error) {
				return CommandResult{Stderr: "osascript permission denied", ExitCode: 1}, errors.New("exit 1")
			},
		}
		if _, err := pickDarwin(context.Background(), ModeFile, r); err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestPickLinux(t *testing.T) {
	guiEnv := func(k string) string {
		if k == "DISPLAY" {
			return ":0"
		}
		return ""
	}
	waylandEnv := func(k string) string {
		if k == "WAYLAND_DISPLAY" {
			return "wayland-0"
		}
		return ""
	}
	headlessEnv := func(string) string { return "" }

	t.Run("headless session returns UnsupportedError", func(t *testing.T) {
		r := &mockRunner{bins: map[string]string{"zenity": "/usr/bin/zenity"}}
		_, err := pickLinux(context.Background(), ModeFile, r, headlessEnv)
		var unsupported *UnsupportedError
		if !errors.As(err, &unsupported) {
			t.Fatalf("expected UnsupportedError, got %v", err)
		}
	})

	t.Run("missing binaries returns UnsupportedError", func(t *testing.T) {
		r := &mockRunner{bins: map[string]string{}}
		_, err := pickLinux(context.Background(), ModeFile, r, guiEnv)
		var unsupported *UnsupportedError
		if !errors.As(err, &unsupported) {
			t.Fatalf("expected UnsupportedError, got %v", err)
		}
	})

	t.Run("zenity file and folder", func(t *testing.T) {
		r := &mockRunner{
			bins: map[string]string{"zenity": "/usr/bin/zenity"},
			runFunc: func(_ context.Context, name string, args ...string) (CommandResult, error) {
				if name != "/usr/bin/zenity" {
					t.Fatalf("unexpected bin %q", name)
				}
				joined := strings.Join(args, " ")
				if strings.Contains(joined, "--directory") {
					return CommandResult{Stdout: "/data/lake/\n"}, nil
				}
				return CommandResult{Stdout: "/data/lake/events.parquet\n"}, nil
			},
		}
		res, err := pickLinux(context.Background(), ModeFile, r, guiEnv)
		if err != nil || res.Path != "/data/lake/events.parquet" {
			t.Fatalf("unexpected file result: %+v, err=%v", res, err)
		}
		res, err = pickLinux(context.Background(), ModeFolder, r, waylandEnv)
		if err != nil || res.Path != "/data/lake" {
			t.Fatalf("unexpected folder result: %+v, err=%v", res, err)
		}
	})

	t.Run("kdialog fallback and cancel exit code 1", func(t *testing.T) {
		r := &mockRunner{
			bins: map[string]string{"kdialog": "/usr/bin/kdialog"},
			runFunc: func(_ context.Context, name string, args ...string) (CommandResult, error) {
				if name != "/usr/bin/kdialog" || args[0] != "--getexistingdirectory" {
					t.Fatalf("unexpected kdialog call: %s %v", name, args)
				}
				return CommandResult{ExitCode: 1}, errors.New("exit 1")
			},
		}
		res, err := pickLinux(context.Background(), ModeFolder, r, guiEnv)
		if err != nil || !res.Cancelled {
			t.Fatalf("expected cancel on exit 1, got %+v, err=%v", res, err)
		}
	})

	t.Run("yad fallback", func(t *testing.T) {
		r := &mockRunner{
			bins: map[string]string{"yad": "/usr/bin/yad"},
			runFunc: func(_ context.Context, name string, args ...string) (CommandResult, error) {
				if name != "/usr/bin/yad" || args[0] != "--file" {
					t.Fatalf("unexpected yad call: %s %v", name, args)
				}
				return CommandResult{Stdout: "/srv/data/orders.csv\n"}, nil
			},
		}
		res, err := pickLinux(context.Background(), ModeFile, r, guiEnv)
		if err != nil || res.Path != "/srv/data/orders.csv" {
			t.Fatalf("unexpected yad result: %+v, err=%v", res, err)
		}
	})
}

func TestPickWindows(t *testing.T) {
	t.Run("pwsh file mode sets UTF8 encoding and STA", func(t *testing.T) {
		r := &mockRunner{
			bins: map[string]string{"pwsh": `C:\Program Files\PowerShell\7\pwsh.exe`},
			runFunc: func(_ context.Context, name string, args ...string) (CommandResult, error) {
				if !strings.HasSuffix(name, "pwsh.exe") {
					t.Fatalf("expected pwsh, got %q", name)
				}
				joined := strings.Join(args, " ")
				if !strings.Contains(joined, "-STA") || !strings.Contains(joined, "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8") {
					t.Fatalf("missing STA or UTF8 encoding in args: %s", joined)
				}
				if !strings.Contains(joined, "OpenFileDialog") {
					t.Fatalf("expected OpenFileDialog in script: %s", joined)
				}
				return CommandResult{Stdout: "C:\\Data\\sales.parquet\r\n"}, nil
			},
		}
		res, err := pickWindows(context.Background(), ModeFile, r)
		if err != nil || res.Cancelled || res.Path != `C:\Data\sales.parquet` {
			t.Fatalf("unexpected result: %+v, err=%v", res, err)
		}
	})

	t.Run("powershell.exe folder mode", func(t *testing.T) {
		r := &mockRunner{
			bins: map[string]string{"powershell.exe": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`},
			runFunc: func(_ context.Context, _ string, args ...string) (CommandResult, error) {
				if !strings.Contains(strings.Join(args, " "), "FolderBrowserDialog") {
					t.Fatalf("expected FolderBrowserDialog in script: %v", args)
				}
				return CommandResult{Stdout: "C:\\Data\\Lake\r\n"}, nil
			},
		}
		res, err := pickWindows(context.Background(), ModeFolder, r)
		if err != nil || res.Cancelled || res.Path != `C:\Data\Lake` {
			t.Fatalf("unexpected result: %+v, err=%v", res, err)
		}
	})

	t.Run("cancel exit code 10 vs error exit code 1", func(t *testing.T) {
		rCancel := &mockRunner{
			bins: map[string]string{"pwsh": "pwsh"},
			runFunc: func(_ context.Context, _ string, _ ...string) (CommandResult, error) {
				return CommandResult{ExitCode: windowsCancelExitCode}, errors.New("exit 10")
			},
		}
		res, err := pickWindows(context.Background(), ModeFile, rCancel)
		if err != nil || !res.Cancelled {
			t.Fatalf("expected cancelled on exit 10, got %+v, err=%v", res, err)
		}

		rErr := &mockRunner{
			bins: map[string]string{"pwsh": "pwsh"},
			runFunc: func(_ context.Context, _ string, _ ...string) (CommandResult, error) {
				return CommandResult{ExitCode: 1, Stderr: "assembly load failed"}, errors.New("exit 1")
			},
		}
		if _, err := pickWindows(context.Background(), ModeFile, rErr); err == nil {
			t.Fatalf("expected error on exit 1")
		}
	})

	t.Run("missing powershell returns UnsupportedError", func(t *testing.T) {
		r := &mockRunner{bins: map[string]string{}}
		_, err := pickWindows(context.Background(), ModeFile, r)
		var unsupported *UnsupportedError
		if !errors.As(err, &unsupported) {
			t.Fatalf("expected UnsupportedError, got %v", err)
		}
	})
}

func TestLoopbackGatingAndSymlinkAllowlist(t *testing.T) {
	reqLoopback := &http.Request{RemoteAddr: "127.0.0.1:54321", Header: http.Header{}}
	if !isLoopbackRequest(reqLoopback) {
		t.Fatalf("expected 127.0.0.1 to be loopback")
	}

	reqIPv6 := &http.Request{RemoteAddr: "[::1]:8000", Header: http.Header{}}
	if !isLoopbackRequest(reqIPv6) {
		t.Fatalf("expected ::1 to be loopback")
	}

	reqRemote := &http.Request{RemoteAddr: "10.0.0.12:44321", Header: http.Header{}}
	if isLoopbackRequest(reqRemote) {
		t.Fatalf("expected 10.0.0.12 to be rejected as non-loopback")
	}

	reqProxied := &http.Request{
		RemoteAddr: "127.0.0.1:54321",
		Header:     http.Header{"X-Forwarded-For": []string{"203.0.113.42"}},
	}
	if isLoopbackRequest(reqProxied) {
		t.Fatalf("expected non-loopback X-Forwarded-For to be rejected")
	}

	// Symlink traversal escape check
	allowedDir := t.TempDir()
	outsideDir := t.TempDir()
	escapeLink := filepath.Join(allowedDir, "escape")
	if err := os.Symlink(outsideDir, escapeLink); err != nil {
		t.Skipf("symlinks unavailable in test environment: %v", err)
	}

	sec := services.SecurityPolicy{AllowedDirs: []string{allowedDir}}
	if isPathAllowedWithSymlinks(sec, escapeLink) {
		t.Fatalf("expected unresolved symlink escaping allowedDir to be rejected")
	}
	resolvedEscape, err := filepath.EvalSymlinks(escapeLink)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if isPathAllowedWithSymlinks(sec, resolvedEscape) {
		t.Fatalf("expected symlink resolving outside allowedDir to be rejected")
	}
	resolvedAllowed, err := filepath.EvalSymlinks(allowedDir)
	if err != nil {
		t.Fatalf("EvalSymlinks allowedDir: %v", err)
	}
	if !isPathAllowedWithSymlinks(sec, resolvedAllowed) {
		t.Fatalf("expected resolved allowedDir to be allowed")
	}
}
