package commands

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/appsyslab/ducklens/duckengine"
)

const (
	// ExitOK indicates success, all checks passed, or no diff (or --fail-on-diff unset).
	ExitOK = 0
	// ExitCheckFailed indicates a contract check failure or diff found with --fail-on-diff.
	ExitCheckFailed = 1
	// ExitError indicates a usage, configuration, YAML, SQL, or runtime error.
	ExitError = 2
)

// OpenOptions describes the parsed options for `ducklens open`.
type OpenOptions struct {
	Dir      string
	Port     int
	ReadOnly bool
	JSON     bool
}

// OpenSummary is emitted by `ducklens open`.
type OpenSummary struct {
	Root        string `json:"root"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Version     int    `json:"version"`
	Port        int    `json:"port"`
	ReadOnly    bool   `json:"read_only"`
	Sources     int    `json:"sources"`
	Queries     int    `json:"queries"`
	Notebooks   int    `json:"notebooks"`
	Charts      int    `json:"charts"`
	Contracts   int    `json:"contracts"`
	Diffs       int    `json:"diffs"`
}

// ContractCheckEntry holds the outcome of checking one contract file.
type ContractCheckEntry struct {
	File   string                       `json:"file"`
	Name   string                       `json:"name"`
	Result duckengine.ContractRunResult `json:"result"`
}

// CheckReport aggregates one or more contract check runs.
type CheckReport struct {
	Passed   bool                 `json:"passed"`
	Strict   bool                 `json:"strict"`
	Total    int                  `json:"total"`
	Failed   int                  `json:"failed"`
	Warnings int                  `json:"warnings"`
	Results  []ContractCheckEntry `json:"results"`
}

// paramFlags collects repeatable --param k=v flags.
type paramFlags []string

func (p *paramFlags) String() string { return strings.Join(*p, ",") }
func (p *paramFlags) Set(v string) error {
	if !strings.Contains(v, "=") {
		return fmt.Errorf("invalid --param %q (expected key=value)", v)
	}
	*p = append(*p, v)
	return nil
}

// RunOpenCLI validates a Git-native workspace folder and prints its summary.
// Returns (opts, exitCode) so callers like main.go can optionally boot the local HTTP server.
func RunOpenCLI(args []string, stdout, stderr io.Writer) (OpenOptions, int) {
	var opts OpenOptions
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.IntVar(&opts.Port, "port", 8002, "Local HTTP server port")
	fs.BoolVar(&opts.ReadOnly, "read-only", false, "Open workspace in read-only mode")
	fs.BoolVar(&opts.JSON, "json", false, "Emit structured JSON summary to stdout")

	flags, positional := splitFlagsAndPositionals(args, map[string]bool{"port": true})
	if err := fs.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, ExitOK
		}
		return opts, ExitError
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "Usage: ducklens open <dir> [--port 8002] [--read-only] [--json]")
		return opts, ExitError
	}
	if opts.Port <= 0 || opts.Port > 65535 {
		fmt.Fprintf(stderr, "invalid --port %d (must be 1-65535)\n", opts.Port)
		return opts, ExitError
	}
	opts.Dir = positional[0]

	ws, err := duckengine.LoadWorkspaceDir(opts.Dir)
	if err != nil {
		fmt.Fprintf(stderr, "open error: %v\n", err)
		return opts, ExitError
	}
	opts.Dir = ws.Root

	summary := OpenSummary{
		Root:        ws.Root,
		Name:        ws.Manifest.Name,
		Description: ws.Manifest.Description,
		Version:     ws.Manifest.Version,
		Port:        opts.Port,
		ReadOnly:    opts.ReadOnly,
		Sources:     len(ws.Sources),
		Queries:     len(ws.Queries),
		Notebooks:   len(ws.Notebooks),
		Charts:      len(ws.Charts),
		Contracts:   len(ws.Contracts),
		Diffs:       len(ws.Diffs),
	}

	if opts.JSON {
		if err := writeJSON(stdout, summary); err != nil {
			fmt.Fprintf(stderr, "open error: %v\n", err)
			return opts, ExitError
		}
		return opts, ExitOK
	}

	fmt.Fprintf(stdout, "Workspace: %s (%s)\n", summary.Name, summary.Root)
	fmt.Fprintf(stdout, "Layout:    %d sources, %d queries, %d notebooks, %d charts, %d contracts, %d diffs\n",
		summary.Sources, summary.Queries, summary.Notebooks, summary.Charts, summary.Contracts, summary.Diffs)
	fmt.Fprintf(stdout, "Server:    http://127.0.0.1:%d (read-only: %t)\n", summary.Port, summary.ReadOnly)
	return opts, ExitOK
}

// RunQueryCLI executes a SQL file directly against DuckDB without starting an HTTP server.
func RunQueryCLI(args []string, stdout, stderr io.Writer) int {
	var (
		params    paramFlags
		workspace string
		format    string
		asJSON    bool
		limit     int
		output    string
	)
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Var(&params, "param", "Query parameter as key=value (repeatable)")
	fs.StringVar(&workspace, "workspace", "", "Path to a Git-native workspace directory")
	fs.StringVar(&format, "format", "table", "Output format: table, csv, or json")
	fs.BoolVar(&asJSON, "json", false, "Emit structured JSON result to stdout")
	fs.IntVar(&limit, "limit", 1000, "Maximum number of rows to return")
	fs.StringVar(&output, "output", "", "Write output to file (.parquet, .csv, or .json)")

	flags, positional := splitFlagsAndPositionals(args, map[string]bool{
		"param": true, "workspace": true, "format": true, "limit": true, "output": true,
	})
	if err := fs.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitError
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "Usage: ducklens run <query.sql> [--param k=v ...] [--workspace <dir>] [--format table|csv|json] [--json] [--limit 1000] [--output <file>]")
		return ExitError
	}
	queryPath := positional[0]

	if asJSON {
		format = "json"
	}
	format = strings.ToLower(strings.TrimSpace(format))
	switch format {
	case "table", "csv", "json":
	default:
		fmt.Fprintf(stderr, "invalid --format %q (expected table, csv, or json)\n", format)
		return ExitError
	}

	sc, err := loadSessionContext(workspace)
	if err != nil {
		fmt.Fprintf(stderr, "run error: %v\n", err)
		return ExitError
	}

	raw, err := os.ReadFile(queryPath)
	if err != nil {
		fmt.Fprintf(stderr, "run error: reading %s: %v\n", queryPath, err)
		return ExitError
	}
	fm, sqlBody, err := duckengine.ParseSQLFrontMatter(raw)
	if err != nil {
		fmt.Fprintf(stderr, "run error: %s: %v\n", queryPath, err)
		return ExitError
	}

	mergedParams, err := mergeQueryParams(fm.Params, params)
	if err != nil {
		fmt.Fprintf(stderr, "run error: %v\n", err)
		return ExitError
	}

	finalSQL, err := duckengine.SubstituteSQLParams(sqlBody, mergedParams)
	if err != nil {
		fmt.Fprintf(stderr, "run error: %v\n", err)
		return ExitError
	}

	engine := duckengine.New(60 * time.Second)
	defer func() { _ = engine.Close() }()
	ctx := context.Background()

	if output != "" {
		ext := strings.ToLower(filepath.Ext(output))
		if ext == ".parquet" {
			if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
				fmt.Fprintf(stderr, "run error: creating output dir: %v\n", err)
				return ExitError
			}
			escapedPath := strings.ReplaceAll(output, "'", "''")
			trimmedSQL := strings.TrimRight(strings.TrimSpace(finalSQL), ";")
			copySQL := fmt.Sprintf("COPY (%s) TO '%s' (FORMAT PARQUET)", trimmedSQL, escapedPath)
			if _, err := engine.ExecuteSQL(ctx, copySQL, sc, 1); err != nil {
				fmt.Fprintf(stderr, "run error: writing parquet output: %v\n", err)
				return ExitError
			}
			if asJSON {
				_ = writeJSON(stdout, map[string]any{"output": output, "format": "parquet"})
			} else {
				fmt.Fprintf(stdout, "Wrote parquet output to %s\n", output)
			}
			return ExitOK
		}
	}

	result, err := engine.ExecuteSQL(ctx, finalSQL, sc, limit)
	if err != nil {
		fmt.Fprintf(stderr, "run error: %v\n", err)
		return ExitError
	}

	if output != "" {
		ext := strings.ToLower(filepath.Ext(output))
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			fmt.Fprintf(stderr, "run error: creating output dir: %v\n", err)
			return ExitError
		}
		f, err := os.Create(output)
		if err != nil {
			fmt.Fprintf(stderr, "run error: creating output file: %v\n", err)
			return ExitError
		}
		var writeErr error
		switch ext {
		case ".csv":
			writeErr = writeResultCSV(f, result)
		case ".json":
			writeErr = writeJSON(f, result)
		default:
			_ = f.Close()
			fmt.Fprintf(stderr, "run error: unsupported --output extension %q (expected .parquet, .csv, or .json)\n", ext)
			return ExitError
		}
		closeErr := f.Close()
		if writeErr != nil {
			fmt.Fprintf(stderr, "run error: writing output: %v\n", writeErr)
			return ExitError
		}
		if closeErr != nil {
			fmt.Fprintf(stderr, "run error: closing output: %v\n", closeErr)
			return ExitError
		}
		if asJSON {
			_ = writeJSON(stdout, map[string]any{
				"output":      output,
				"format":      strings.TrimPrefix(ext, "."),
				"row_count":   result.RowCount,
				"truncated":   result.Truncated,
				"duration_ms": result.DurationMs,
			})
		} else {
			fmt.Fprintf(stdout, "Wrote %d rows to %s\n", result.RowCount, output)
		}
		return ExitOK
	}

	switch format {
	case "json":
		if err := writeJSON(stdout, result); err != nil {
			fmt.Fprintf(stderr, "run error: %v\n", err)
			return ExitError
		}
	case "csv":
		if err := writeResultCSV(stdout, result); err != nil {
			fmt.Fprintf(stderr, "run error: %v\n", err)
			return ExitError
		}
	default:
		writeResultTable(stdout, result)
	}
	return ExitOK
}

// RunCheckCLI runs one ODCS v3 contract YAML file or all contract YAML files in a directory.
func RunCheckCLI(args []string, stdout, stderr io.Writer) int {
	var (
		workspace string
		asJSON    bool
		strict    bool
	)
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&workspace, "workspace", "", "Path to a Git-native workspace directory")
	fs.BoolVar(&asJSON, "json", false, "Emit structured JSON report to stdout")
	fs.BoolVar(&strict, "strict", false, "Fail on warnings as well as errors")

	flags, positional := splitFlagsAndPositionals(args, map[string]bool{"workspace": true})
	if err := fs.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitError
	}
	var targetPath string
	switch len(positional) {
	case 0:
		if strings.TrimSpace(workspace) == "" {
			fmt.Fprintln(stderr, "Usage: ducklens check [contract.yaml|contracts-dir] [--workspace <dir>] [--json] [--strict]")
			return ExitError
		}
		targetPath = filepath.Join(workspace, "contracts")
	case 1:
		targetPath = positional[0]
	default:
		fmt.Fprintln(stderr, "Usage: ducklens check [contract.yaml|contracts-dir] [--workspace <dir>] [--json] [--strict]")
		return ExitError
	}

	sc, err := loadSessionContext(workspace)
	if err != nil {
		fmt.Fprintf(stderr, "check error: %v\n", err)
		return ExitError
	}

	files, err := collectContractFiles(targetPath)
	if err != nil {
		fmt.Fprintf(stderr, "check error: %v\n", err)
		return ExitError
	}

	engine := duckengine.New(60 * time.Second)
	defer func() { _ = engine.Close() }()
	ctx := context.Background()

	report := CheckReport{
		Passed:  true,
		Strict:  strict,
		Total:   len(files),
		Results: make([]ContractCheckEntry, 0, len(files)),
	}

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "check error: reading %s: %v\n", path, err)
			return ExitError
		}
		spec, err := duckengine.ParseContractYAML(raw)
		if err != nil {
			fmt.Fprintf(stderr, "check error: parsing %s: %v\n", path, err)
			return ExitError
		}
		res, err := engine.RunContract(ctx, sc, spec)
		if err != nil {
			fmt.Fprintf(stderr, "check error: running %s: %v\n", path, err)
			return ExitError
		}
		name := spec.Name
		if name == "" {
			name = filepath.Base(path)
		}
		report.Results = append(report.Results, ContractCheckEntry{
			File:   path,
			Name:   name,
			Result: res,
		})
		report.Warnings += res.WarnCount
		if res.ErrorCount > 0 || (strict && res.WarnCount > 0) {
			report.Passed = false
			report.Failed++
		}
	}

	if asJSON {
		if err := writeJSON(stdout, report); err != nil {
			fmt.Fprintf(stderr, "check error: %v\n", err)
			return ExitError
		}
	} else {
		for _, entry := range report.Results {
			status := "PASS"
			if entry.Result.ErrorCount > 0 || (strict && entry.Result.WarnCount > 0) {
				status = "FAIL"
			} else if entry.Result.WarnCount > 0 {
				status = "WARN"
			}
			fmt.Fprintf(stdout, "[%s] %s (%d rows, %d errors, %d warnings, %dms)\n",
				status, entry.Name, entry.Result.RowCount, entry.Result.ErrorCount, entry.Result.WarnCount, entry.Result.DurationMs)
			for _, chk := range entry.Result.Checks {
				if !chk.Passed {
					fmt.Fprintf(stdout, "  - [%s] %s: %s\n", strings.ToUpper(chk.Severity), chk.Name, chk.Message)
				}
			}
		}
		if report.Passed {
			fmt.Fprintf(stdout, "Checked %d contract(s): all passed\n", report.Total)
		} else {
			fmt.Fprintf(stdout, "Checked %d contract(s): %d failed\n", report.Total, report.Failed)
		}
	}

	if !report.Passed {
		return ExitCheckFailed
	}
	return ExitOK
}

// RunDiffCLI executes a data diff from either a diff YAML file or --left/--right/--keys flags.
func RunDiffCLI(args []string, stdout, stderr io.Writer) int {
	var (
		leftSpec   string
		rightSpec  string
		keysRaw    string
		workspace  string
		samplePct  int
		asJSON     bool
		failOnDiff bool
	)
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&leftSpec, "left", "", "Left target spec (source:name | workspace_table:name | uc:cat.sch.tbl | sql:query)")
	fs.StringVar(&rightSpec, "right", "", "Right target spec (source:name | workspace_table:name | uc:cat.sch.tbl | sql:query)")
	fs.StringVar(&keysRaw, "keys", "", "Comma-separated key column names")
	fs.StringVar(&workspace, "workspace", "", "Path to a Git-native workspace directory")
	fs.IntVar(&samplePct, "sample-pct", 100, "Sample percentage (1, 10, 25, or 100)")
	fs.BoolVar(&asJSON, "json", false, "Emit structured JSON result to stdout")
	fs.BoolVar(&failOnDiff, "fail-on-diff", false, "Exit with code 1 if any schema or row differences are found")

	flags, positional := splitFlagsAndPositionals(args, map[string]bool{
		"left": true, "right": true, "keys": true, "workspace": true, "sample-pct": true,
	})
	if err := fs.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitError
	}

	var req duckengine.DiffRequest
	switch {
	case len(positional) == 1 && leftSpec == "" && rightSpec == "":
		diffFile, err := duckengine.LoadDiffYAMLFile(positional[0])
		if err != nil {
			fmt.Fprintf(stderr, "diff error: %v\n", err)
			return ExitError
		}
		req = duckengine.DiffRequest{
			Left:       diffFile.Left,
			Right:      diffFile.Right,
			KeyColumns: diffFile.KeyColumns,
			SamplePct:  diffFile.SamplePct,
		}
		if samplePct != 100 || req.SamplePct == 0 {
			req.SamplePct = samplePct
		}
	case len(positional) == 0 && leftSpec != "" && rightSpec != "" && keysRaw != "":
		left, err := parseDiffTargetSpec(leftSpec)
		if err != nil {
			fmt.Fprintf(stderr, "diff error: invalid --left: %v\n", err)
			return ExitError
		}
		right, err := parseDiffTargetSpec(rightSpec)
		if err != nil {
			fmt.Fprintf(stderr, "diff error: invalid --right: %v\n", err)
			return ExitError
		}
		var keys []string
		for _, k := range strings.Split(keysRaw, ",") {
			if t := strings.TrimSpace(k); t != "" {
				keys = append(keys, t)
			}
		}
		req = duckengine.DiffRequest{
			Left:       left,
			Right:      right,
			KeyColumns: keys,
			SamplePct:  samplePct,
		}
	default:
		fmt.Fprintln(stderr, "Usage: ducklens diff <diff.yaml> | --left <spec> --right <spec> --keys k1,k2 [--workspace <dir>] [--sample-pct 100] [--json] [--fail-on-diff]")
		return ExitError
	}

	sc, err := loadSessionContext(workspace)
	if err != nil {
		fmt.Fprintf(stderr, "diff error: %v\n", err)
		return ExitError
	}

	engine := duckengine.New(60 * time.Second)
	defer func() { _ = engine.Close() }()

	res, err := engine.RunDataDiff(context.Background(), sc, req)
	if err != nil {
		fmt.Fprintf(stderr, "diff error: %v\n", err)
		return ExitError
	}

	hasDiff := len(res.SchemaChanges) > 0 || res.LeftOnlyCount > 0 || res.RightOnlyCount > 0 || res.ChangedRowCount > 0

	if asJSON {
		if err := writeJSON(stdout, res); err != nil {
			fmt.Fprintf(stderr, "diff error: %v\n", err)
			return ExitError
		}
	} else {
		fmt.Fprintf(stdout, "Rows: left=%d right=%d | left_only=%d right_only=%d changed=%d unchanged=%d | schema_changes=%d (%dms)\n",
			res.TotalLeftRows, res.TotalRightRows, res.LeftOnlyCount, res.RightOnlyCount, res.ChangedRowCount, res.UnchangedRowCount, len(res.SchemaChanges), res.DurationMs)
		for _, scChange := range res.SchemaChanges {
			fmt.Fprintf(stdout, "  schema %s: %s (%s -> %s)\n", scChange.ChangeType, scChange.Column, scChange.LeftType, scChange.RightType)
		}
	}

	if failOnDiff && hasDiff {
		return ExitCheckFailed
	}
	return ExitOK
}

func loadSessionContext(workspaceDir string) (duckengine.SessionContext, error) {
	if strings.TrimSpace(workspaceDir) == "" {
		return duckengine.SessionContext{}, nil
	}
	ws, err := duckengine.LoadWorkspaceDir(workspaceDir)
	if err != nil {
		return duckengine.SessionContext{}, err
	}
	return ws.SessionContext(), nil
}

func mergeQueryParams(declared []duckengine.QueryParam, cliParams []string) ([]duckengine.QueryParam, error) {
	byName := make(map[string]duckengine.QueryParam, len(declared)+len(cliParams))
	order := make([]string, 0, len(declared)+len(cliParams))
	for _, p := range declared {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		if _, exists := byName[name]; !exists {
			order = append(order, name)
		}
		byName[name] = p
	}
	for _, raw := range cliParams {
		k, v, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("invalid --param %q (expected key=value)", raw)
		}
		name := strings.TrimSpace(k)
		existing, exists := byName[name]
		if !exists {
			order = append(order, name)
			existing = duckengine.QueryParam{Name: name}
		}
		existing.Value = v
		byName[name] = existing
	}
	out := make([]duckengine.QueryParam, 0, len(order))
	for _, name := range order {
		out = append(out, byName[name])
	}
	return out, nil
}

func collectContractFiles(target string) ([]string, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{target}, nil
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".yaml" || ext == ".yml" {
			files = append(files, filepath.Join(target, e.Name()))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no contract YAML files found in %q", target)
	}
	return files, nil
}

func parseDiffTargetSpec(raw string) (duckengine.DiffTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return duckengine.DiffTarget{}, errors.New("empty target spec")
	}
	prefix, rest, hasColon := strings.Cut(trimmed, ":")
	if !hasColon {
		return duckengine.DiffTarget{Kind: "source", Name: trimmed}, nil
	}
	switch strings.ToLower(strings.TrimSpace(prefix)) {
	case "source":
		return duckengine.DiffTarget{Kind: "source", Name: strings.TrimSpace(rest)}, nil
	case "workspace_table", "table":
		return duckengine.DiffTarget{Kind: "workspace_table", Name: strings.TrimSpace(rest)}, nil
	case "sql":
		return duckengine.DiffTarget{Kind: "sql", SQL: strings.TrimSpace(rest)}, nil
	case "uc":
		parts := strings.Split(strings.TrimSpace(rest), ".")
		if len(parts) != 3 {
			return duckengine.DiffTarget{}, fmt.Errorf("uc target must be uc:<catalog>.<schema>.<table>, got %q", raw)
		}
		return duckengine.DiffTarget{Kind: "uc", Catalog: parts[0], Schema: parts[1], Table: parts[2]}, nil
	default:
		return duckengine.DiffTarget{}, fmt.Errorf("unknown target kind %q in %q", prefix, raw)
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeResultCSV(w io.Writer, res *duckengine.QueryResult) error {
	cw := csv.NewWriter(w)
	headers := make([]string, len(res.Columns))
	for i, c := range res.Columns {
		headers[i] = c.Name
	}
	if err := cw.Write(headers); err != nil {
		return err
	}
	record := make([]string, len(res.Columns))
	for _, row := range res.Rows {
		for i := range res.Columns {
			if i < len(row) {
				record[i] = formatCell(row[i])
			} else {
				record[i] = ""
			}
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeResultTable(w io.Writer, res *duckengine.QueryResult) {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	for i, c := range res.Columns {
		if i > 0 {
			_, _ = fmt.Fprint(tw, "\t")
		}
		_, _ = fmt.Fprint(tw, c.Name)
	}
	_, _ = fmt.Fprintln(tw)
	for _, row := range res.Rows {
		for i := range res.Columns {
			if i > 0 {
				_, _ = fmt.Fprint(tw, "\t")
			}
			if i < len(row) {
				_, _ = fmt.Fprint(tw, formatCell(row[i]))
			}
		}
		_, _ = fmt.Fprintln(tw)
	}
	_ = tw.Flush()
	if res.Truncated {
		fmt.Fprintf(w, "(%d rows shown, truncated)\n", res.RowCount)
	} else {
		fmt.Fprintf(w, "(%d rows, %dms)\n", res.RowCount, res.DurationMs)
	}
}

func formatCell(v any) string {
	if v == nil {
		return "NULL"
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

// splitFlagsAndPositionals allows flags to appear after positional arguments
// (e.g. `ducklens run query.sql --param x=1 --json`).
func splitFlagsAndPositionals(args []string, valueFlags map[string]bool) (flags, positional []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			trimmed := strings.TrimLeft(arg, "-")
			if !strings.Contains(trimmed, "=") && valueFlags[trimmed] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return flags, positional
}
