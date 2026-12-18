package pykernel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"go.laravel.com/tracing"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const kernelBootstrapScript = `import sys, json, io, traceback, contextlib, time

ns = {
    "__name__": "__main__",
    "sources": {},
    "sql_results": {},
    "last_sql_rows": [],
}

while True:
    raw = sys.stdin.readline()
    if not raw:
        break
    raw = raw.strip()
    if not raw:
        continue
    req = json.loads(raw)
    code = req.get("code", "")
    if "sources" in req and isinstance(req["sources"], dict):
        ns["sources"] = req["sources"]
    if "sql_results" in req and isinstance(req["sql_results"], dict):
        ns["sql_results"].update(req["sql_results"])
    if "last_sql_rows" in req and isinstance(req["last_sql_rows"], list):
        ns["last_sql_rows"] = req["last_sql_rows"]

    out_buf = io.StringIO()
    err_buf = io.StringIO()
    start = time.monotonic()
    exit_code = 0
    try:
        with contextlib.redirect_stdout(out_buf), contextlib.redirect_stderr(err_buf):
            compiled = compile(code, "<notebook-cell>", "exec")
            exec(compiled, ns)
    except Exception:
        exit_code = 1
        traceback.print_exc(file=err_buf)

    duration_ms = int((time.monotonic() - start) * 1000)
    resp = {
        "stdout": out_buf.getvalue(),
        "stderr": err_buf.getvalue().strip(),
        "exit_code": exit_code,
        "duration_ms": duration_ms,
    }
    sys.stdout.write(json.dumps(resp) + "\n")
    sys.stdout.flush()
`

type ExecResult struct {
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	ExitCode   int    `json:"exit_code"`
	DurationMs int64  `json:"duration_ms"`
}

type kernelProcess struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr *bytes.Buffer
}

type Manager struct {
	enabled   bool
	pythonBin string
	pipCfg    PipConfig
	onRestart func(ctx context.Context, key, reason string)
	mu        sync.Mutex
	kernels   map[string]*kernelProcess
}

func NewManager(enabled bool) *Manager {
	return NewManagerWithPython(enabled, "")
}

func NewManagerWithPython(enabled bool, pythonBin string) *Manager {
	return &Manager{
		enabled:   enabled,
		pythonBin: strings.TrimSpace(pythonBin),
		kernels:   make(map[string]*kernelProcess),
	}
}

func (m *Manager) SetRestartHook(fn func(ctx context.Context, key, reason string)) {
	m.mu.Lock()
	m.onRestart = fn
	m.mu.Unlock()
}

func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.kernels)
}

func (m *Manager) Enabled() bool {
	return m.enabled
}

func (m *Manager) ShutdownAll() {
	m.mu.Lock()
	all := make([]*kernelProcess, 0, len(m.kernels))
	for k, kp := range m.kernels {
		all = append(all, kp)
		delete(m.kernels, k)
	}
	m.mu.Unlock()

	for _, kp := range all {
		if kp == nil {
			continue
		}
		if kp.stdin != nil {
			_ = kp.stdin.Close()
		}
		if kp.cmd != nil && kp.cmd.Process != nil {
			_ = kp.cmd.Process.Kill()
			_ = kp.cmd.Wait()
		}
	}
}

func (m *Manager) Execute(ctx context.Context, key string, code string, sources map[string]string, lastSQLRows []map[string]any) (*ExecResult, error) {
	if !m.enabled {
		return nil, fmt.Errorf("Python kernel execution is disabled by server policy (DUCKLENS_ENABLE_PYTHON=false)")
	}
	ctx, span := tracing.Start(ctx, "pykernel.execute", "kernel.key", key)
	defer span.End()

	kp, err := m.getOrStart(key)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	kp.mu.Lock()
	defer kp.mu.Unlock()

	payload, err := json.Marshal(map[string]any{
		"code":          code,
		"sources":       sources,
		"last_sql_rows": lastSQLRows,
	})
	if err != nil {
		return nil, err
	}

	if _, err := kp.stdin.Write(append(payload, '\n')); err != nil {
		m.RestartWithContext(ctx, key, "write_error")
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, fmt.Errorf("writing to Python kernel: %w", err)
	}

	type readRes struct {
		line string
		err  error
	}
	ch := make(chan readRes, 1)
	go func() {
		line, readErr := kp.reader.ReadString('\n')
		ch <- readRes{line: line, err: readErr}
	}()

	timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	select {
	case <-timeoutCtx.Done():
		m.RestartWithContext(ctx, key, "timeout")
		err := fmt.Errorf("Python cell timed out after 30 seconds (kernel restarted)")
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	case res := <-ch:
		if res.err != nil {
			errDetail := kp.stderr.String()
			m.RestartWithContext(ctx, key, "unexpected_exit")
			span.RecordError(res.err)
			span.SetStatus(codes.Error, res.err.Error())
			if errDetail != "" {
				return nil, fmt.Errorf("Python kernel exited (%v): %s", res.err, errDetail)
			}
			return nil, fmt.Errorf("Python kernel exited unexpectedly: %w", res.err)
		}
		var out ExecResult
		if err := json.Unmarshal([]byte(res.line), &out); err != nil {
			return nil, fmt.Errorf("decoding Python kernel response: %w", err)
		}
		span.SetAttributes(
			attribute.Int("pykernel.exit_code", out.ExitCode),
			attribute.Int64("pykernel.duration_ms", out.DurationMs),
		)
		return &out, nil
	}
}

func (m *Manager) Restart(key string) {
	m.RestartWithContext(context.Background(), key, "manual")
}

func (m *Manager) RestartWithContext(ctx context.Context, key string, reason string) {
	ctx, span := tracing.Start(ctx, "pykernel.restart",
		"kernel.key", key,
		"kernel.restart_reason", reason,
	)
	defer span.End()

	m.mu.Lock()
	kp, ok := m.kernels[key]
	if ok {
		delete(m.kernels, key)
	}
	hook := m.onRestart
	m.mu.Unlock()

	if ok && kp != nil {
		if kp.stdin != nil {
			_ = kp.stdin.Close()
		}
		if kp.cmd != nil && kp.cmd.Process != nil {
			_ = kp.cmd.Process.Kill()
			_ = kp.cmd.Wait()
		}
	}

	if hook != nil {
		hook(ctx, key, reason)
	}
}

func (m *Manager) getOrStart(key string) (*kernelProcess, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if kp, ok := m.kernels[key]; ok {
		return kp, nil
	}

	pyBin, err := resolvePythonBin(m.pythonBin)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(pyBin, "-u", "-c", kernelBootstrapScript)
	cmd.Env = sanitizedPythonEnv()
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting Python kernel: %w", err)
	}

	kp := &kernelProcess{
		cmd:    cmd,
		stdin:  stdin,
		reader: bufio.NewReader(stdout),
		stderr: &stderrBuf,
	}
	m.kernels[key] = kp
	return kp, nil
}

func venvPythonCandidates(venvDir string) []string {
	return venvPythonCandidatesForOS(venvDir, runtime.GOOS)
}

func venvPythonCandidatesForOS(venvDir, goos string) []string {
	if goos == "windows" {
		return []string{
			filepath.Join(venvDir, "Scripts", "python.exe"),
			filepath.Join(venvDir, "Scripts", "python3.exe"),
			filepath.Join(venvDir, "bin", "python3"),
			filepath.Join(venvDir, "bin", "python"),
		}
	}
	return []string{
		filepath.Join(venvDir, "bin", "python3"),
		filepath.Join(venvDir, "bin", "python"),
		filepath.Join(venvDir, "Scripts", "python.exe"),
	}
}

func resolvePythonBin(configured string) (string, error) {
	candidates := make([]string, 0, 12)
	if configured != "" {
		candidates = append(candidates, configured)
	}
	if envBin := strings.TrimSpace(os.Getenv("DUCKLENS_PYTHON_BIN")); envBin != "" {
		candidates = append(candidates, envBin)
	}
	if venv := strings.TrimSpace(os.Getenv("VIRTUAL_ENV")); venv != "" {
		candidates = append(candidates, venvPythonCandidates(venv)...)
	}
	for _, localVenv := range []string{".venv", "venv"} {
		candidates = append(candidates, venvPythonCandidates(localVenv)...)
	}

	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs, nil
			}
			return c, nil
		}
	}

	if pyBin, err := exec.LookPath("python3"); err == nil {
		return pyBin, nil
	}
	if pyBin, err := exec.LookPath("python"); err == nil {
		return pyBin, nil
	}
	return "", fmt.Errorf("Python 3 was not found (set DUCKLENS_PYTHON_BIN or create a .venv)")
}

// sanitizedPythonEnv returns a minimal environment allowlist for Python kernel
// subprocesses so server secrets (APP_KEY, DATABASE_URL, cloud credentials) are
// not exposed via os.environ.
func sanitizedPythonEnv() []string {
	allow := []string{"PATH", "HOME", "LANG", "LC_ALL", "TMPDIR", "TEMP", "TMP", "VIRTUAL_ENV"}
	env := make([]string, 0, len(allow)+1)
	for _, key := range allow {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	env = append(env, "PYTHONUTF8=1")
	return env
}
