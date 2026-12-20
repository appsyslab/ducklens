package duckengine

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	contractAPIVersion = "v3.0.1"
	contractKind       = "DataContract"
	contractTargetView = "_ducklens_contract_target"
)

// ContractSpec defines an ODCS v3-compatible data contract.
type ContractSpec struct {
	APIVersion string                `yaml:"apiVersion" json:"apiVersion"`
	Kind       string                `yaml:"kind" json:"kind"`
	ID         string                `yaml:"id,omitempty" json:"id,omitempty"`
	Name       string                `yaml:"name" json:"name"`
	Version    string                `yaml:"version" json:"version"`
	Dataset    ContractDataset       `yaml:"dataset" json:"dataset"`
	RowCount   *ContractRowCountRule `yaml:"rowCount,omitempty" json:"rowCount,omitempty"`
	Schema     []ContractColumnRule  `yaml:"schema,omitempty" json:"schema,omitempty"`
	Quality    []ContractQualityRule `yaml:"quality,omitempty" json:"quality,omitempty"`
}

// ContractDataset wraps the DuckLens target specification for a contract.
type ContractDataset struct {
	Target DiffTarget `yaml:"target" json:"target"`
}

// ContractRowCountRule defines optional lower and upper bounds on row count.
type ContractRowCountRule struct {
	Min *int64 `yaml:"min,omitempty" json:"min,omitempty"`
	Max *int64 `yaml:"max,omitempty" json:"max,omitempty"`
}

// ContractColumnRule defines schema and quality expectations for a single column.
type ContractColumnRule struct {
	Name          string   `yaml:"name" json:"name"`
	LogicalType   string   `yaml:"logicalType,omitempty" json:"logicalType,omitempty"`
	Required      bool     `yaml:"required,omitempty" json:"required,omitempty"`
	Unique        bool     `yaml:"unique,omitempty" json:"unique,omitempty"`
	NullPctMax    *float64 `yaml:"nullPctMax,omitempty" json:"nullPctMax,omitempty"`
	Min           string   `yaml:"min,omitempty" json:"min,omitempty"`
	Max           string   `yaml:"max,omitempty" json:"max,omitempty"`
	AllowedValues []string `yaml:"allowedValues,omitempty" json:"allowedValues,omitempty"`
}

// ContractQualityRule defines a custom SQL assertion that passes when returning 0 rows.
type ContractQualityRule struct {
	Name     string `yaml:"name" json:"name"`
	SQL      string `yaml:"sql" json:"sql"`
	Severity string `yaml:"severity,omitempty" json:"severity,omitempty"` // "error" | "warn"
}

// ContractCheckResult captures the outcome of a single contract assertion.
type ContractCheckResult struct {
	Name      string `json:"name"`
	Column    string `json:"column,omitempty"`
	CheckType string `json:"check_type"`
	Severity  string `json:"severity"` // "error" | "warn"
	Passed    bool   `json:"passed"`
	Actual    string `json:"actual,omitempty"`
	Expected  string `json:"expected,omitempty"`
	Message   string `json:"message,omitempty"`
}

// ContractRunResult holds the full outcome of executing a data contract.
type ContractRunResult struct {
	Passed         bool                  `json:"passed"`
	ErrorCount     int                   `json:"error_count"`
	WarnCount      int                   `json:"warn_count"`
	RowCount       int64                 `json:"row_count"`
	SchemaChanges  []DiffSchemaChange    `json:"schema_changes"`
	Checks         []ContractCheckResult `json:"checks"`
	DriftSummary   string                `json:"drift_summary"`
	DurationMs     int64                 `json:"duration_ms"`
	SourceWarnings []SourceWarning       `json:"source_warnings,omitempty"`
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugifyContractID(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "contract"
	}
	return s
}

func parseContractInt64(raw string) (int64, bool) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if cleaned == "" || strings.EqualFold(cleaned, "null") {
		return 0, false
	}
	if i, err := strconv.ParseInt(cleaned, 10, 64); err == nil {
		return i, true
	}
	if f, err := strconv.ParseFloat(cleaned, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int64(math.Round(f)), true
	}
	return 0, false
}

func parseContractFloat(raw string) (float64, bool) {
	cleaned := strings.TrimSpace(strings.TrimSuffix(raw, "%"))
	if cleaned == "" || strings.EqualFold(cleaned, "null") {
		return 0, false
	}
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// GenerateContractFromSummary derives a conservative ODCS v3 ContractSpec from a profile SummaryResult.
func GenerateContractFromSummary(name string, target DiffTarget, summary SummaryResult) ContractSpec {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		trimmedName = "data-contract"
	}

	spec := ContractSpec{
		APIVersion: contractAPIVersion,
		Kind:       contractKind,
		ID:         slugifyContractID(trimmedName),
		Name:       trimmedName,
		Version:    "1.0.0",
		Dataset:    ContractDataset{Target: target},
		Schema:     make([]ContractColumnRule, 0, len(summary.Columns)),
	}

	var maxCount int64
	for _, col := range summary.Columns {
		colCount, hasCount := parseContractInt64(col.Count)
		if hasCount && colCount > maxCount {
			maxCount = colCount
		}

		rule := ContractColumnRule{
			Name:        col.ColumnName,
			LogicalType: col.ColumnType,
		}

		if nullPct, ok := parseContractFloat(col.NullPercentage); ok {
			if nullPct == 0 {
				rule.Required = true
				zero := 0.0
				rule.NullPctMax = &zero
			} else {
				bound := math.Min(100, math.Ceil(nullPct*10)/10)
				rule.NullPctMax = &bound
			}
		}

		if approxUnique, hasUnique := parseContractInt64(col.ApproxUnique); hasUnique && hasCount && colCount > 0 {
			if float64(approxUnique) >= float64(colCount)*0.98 && float64(approxUnique) <= float64(colCount)*1.02 {
				rule.Unique = true
			}
		}

		minStr := strings.TrimSpace(col.Min)
		if minStr != "" && !strings.EqualFold(minStr, "null") {
			rule.Min = minStr
		}
		maxStr := strings.TrimSpace(col.Max)
		if maxStr != "" && !strings.EqualFold(maxStr, "null") {
			rule.Max = maxStr
		}

		if len(col.TopValues) > 0 && len(col.TopValues) <= 10 {
			approxUnique, hasUnique := parseContractInt64(col.ApproxUnique)
			totalPct := 0.0
			for _, tv := range col.TopValues {
				totalPct += tv.Pct
			}
			if (hasUnique && approxUnique > 0 && approxUnique <= int64(len(col.TopValues))) || totalPct >= 99.5 {
				vals := make([]string, 0, len(col.TopValues))
				for _, tv := range col.TopValues {
					vals = append(vals, tv.Value)
				}
				rule.AllowedValues = vals
			}
		}

		spec.Schema = append(spec.Schema, rule)
	}

	if maxCount > 0 {
		minRows := int64(math.Floor(float64(maxCount) * 0.5))
		spec.RowCount = &ContractRowCountRule{Min: &minRows}
	}

	return spec
}

// ParseContractYAML parses and validates an ODCS v3 YAML data contract.
func ParseContractYAML(raw []byte) (ContractSpec, error) {
	var spec ContractSpec
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		return ContractSpec{}, fmt.Errorf("parsing contract YAML: %w", err)
	}

	if strings.TrimSpace(spec.APIVersion) == "" {
		spec.APIVersion = contractAPIVersion
	}
	if strings.TrimSpace(spec.Kind) == "" {
		spec.Kind = contractKind
	}
	if strings.TrimSpace(spec.Version) == "" {
		spec.Version = "1.0.0"
	}
	if strings.TrimSpace(spec.Name) == "" {
		if strings.TrimSpace(spec.ID) != "" {
			spec.Name = spec.ID
		} else {
			return ContractSpec{}, fmt.Errorf("contract name is required")
		}
	}
	if strings.TrimSpace(spec.ID) == "" {
		spec.ID = slugifyContractID(spec.Name)
	}
	if strings.TrimSpace(spec.Dataset.Target.Kind) == "" {
		return ContractSpec{}, fmt.Errorf("contract dataset.target.kind is required")
	}
	if spec.RowCount != nil && spec.RowCount.Min != nil && spec.RowCount.Max != nil && *spec.RowCount.Min > *spec.RowCount.Max {
		return ContractSpec{}, fmt.Errorf("rowCount.min (%d) cannot exceed rowCount.max (%d)", *spec.RowCount.Min, *spec.RowCount.Max)
	}

	for i := range spec.Schema {
		col := &spec.Schema[i]
		col.Name = strings.TrimSpace(col.Name)
		if col.Name == "" {
			return ContractSpec{}, fmt.Errorf("schema[%d].name is required", i)
		}
		if col.NullPctMax != nil && (*col.NullPctMax < 0 || *col.NullPctMax > 100) {
			return ContractSpec{}, fmt.Errorf("schema[%d].nullPctMax must be between 0 and 100", i)
		}
	}

	for i := range spec.Quality {
		q := &spec.Quality[i]
		q.Name = strings.TrimSpace(q.Name)
		q.SQL = strings.TrimSpace(q.SQL)
		if q.Name == "" {
			return ContractSpec{}, fmt.Errorf("quality[%d].name is required", i)
		}
		if q.SQL == "" {
			return ContractSpec{}, fmt.Errorf("quality[%d].sql is required", i)
		}
		sev := strings.ToLower(strings.TrimSpace(q.Severity))
		switch sev {
		case "", "error":
			q.Severity = "error"
		case "warn", "warning":
			q.Severity = "warn"
		default:
			return ContractSpec{}, fmt.Errorf("quality[%d].severity must be \"error\" or \"warn\", got %q", i, q.Severity)
		}
	}

	return spec, nil
}

// MarshalYAML serializes the contract specification as ODCS v3 YAML bytes.
func (c ContractSpec) MarshalYAML() ([]byte, error) {
	out := c
	if strings.TrimSpace(out.APIVersion) == "" {
		out.APIVersion = contractAPIVersion
	}
	if strings.TrimSpace(out.Kind) == "" {
		out.Kind = contractKind
	}
	if strings.TrimSpace(out.Version) == "" {
		out.Version = "1.0.0"
	}
	return yaml.Marshal(out)
}

type contractColScan struct {
	rule             ContractColumnRule
	colType          string
	nullCountIdx     int
	distinctCountIdx int
	minIdx           int
	maxIdx           int
	invalidEnumIdx   int
}

func quoteSQLLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// RunContract executes a data contract against its configured target and reports checks and schema drift.
func (e *Engine) RunContract(ctx context.Context, sc SessionContext, spec ContractSpec) (ContractRunResult, error) {
	if strings.TrimSpace(spec.Dataset.Target.Kind) == "" {
		return ContractRunResult{}, fmt.Errorf("contract dataset.target.kind is required")
	}

	targetSelect, err := e.resolveDiffTargetSelect(spec.Dataset.Target)
	if err != nil {
		return ContractRunResult{}, fmt.Errorf("invalid contract target: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, e.QueryTimeout)
	defer cancel()

	lease, err := e.acquireSession(ctx, sc, sessionOpenOptions{})
	if err != nil {
		return ContractRunResult{}, err
	}
	defer lease.release()
	conn, warnings := lease.conn, lease.warnings

	start := time.Now()

	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`CREATE OR REPLACE TEMP VIEW %s AS %s`, contractTargetView, targetSelect)); err != nil {
		lease.taint()
		return ContractRunResult{}, fmt.Errorf("preparing contract target: %w", err)
	}
	defer func() {
		if _, err := conn.ExecContext(context.Background(), fmt.Sprintf(`DROP VIEW IF EXISTS %s`, contractTargetView)); err != nil {
			lease.taint()
		}
	}()

	actualCols, err := describeRelation(ctx, conn, contractTargetView)
	if err != nil {
		return ContractRunResult{}, fmt.Errorf("describing contract target: %w", err)
	}

	actualMap := make(map[string]ColumnInfo, len(actualCols))
	for _, c := range actualCols {
		actualMap[c.Name] = c
	}

	checks := make([]ContractCheckResult, 0)
	schemaChanges := make([]DiffSchemaChange, 0)

	if len(spec.Schema) > 0 {
		expectedCols := make([]ColumnInfo, 0, len(spec.Schema))
		expectedMap := make(map[string]ColumnInfo, len(spec.Schema))
		for _, r := range spec.Schema {
			ci := ColumnInfo{Name: r.Name, Type: r.LogicalType}
			expectedCols = append(expectedCols, ci)
			expectedMap[r.Name] = ci
		}

		// Compare expected contract schema vs actual relation schema.
		for _, ec := range expectedCols {
			ac, ok := actualMap[ec.Name]
			if !ok {
				schemaChanges = append(schemaChanges, DiffSchemaChange{
					Column:     ec.Name,
					ChangeType: "removed",
					LeftType:   ec.Type,
				})
				checks = append(checks, ContractCheckResult{
					Name:      fmt.Sprintf("schema.%s.exists", ec.Name),
					Column:    ec.Name,
					CheckType: "schema_drift",
					Severity:  "error",
					Passed:    false,
					Actual:    "missing",
					Expected:  ec.Type,
					Message:   fmt.Sprintf("Column %q is missing from target", ec.Name),
				})
				continue
			}
			if ec.Type != "" && !strings.EqualFold(ec.Type, ac.Type) {
				schemaChanges = append(schemaChanges, DiffSchemaChange{
					Column:     ec.Name,
					ChangeType: "type_changed",
					LeftType:   ec.Type,
					RightType:  ac.Type,
				})
				checks = append(checks, ContractCheckResult{
					Name:      fmt.Sprintf("schema.%s.type", ec.Name),
					Column:    ec.Name,
					CheckType: "schema_drift",
					Severity:  "error",
					Passed:    false,
					Actual:    ac.Type,
					Expected:  ec.Type,
					Message:   fmt.Sprintf("Column %q type changed from %s to %s", ec.Name, ec.Type, ac.Type),
				})
			}
		}
		for _, ac := range actualCols {
			if _, ok := expectedMap[ac.Name]; !ok {
				schemaChanges = append(schemaChanges, DiffSchemaChange{
					Column:     ac.Name,
					ChangeType: "added",
					RightType:  ac.Type,
				})
				checks = append(checks, ContractCheckResult{
					Name:      fmt.Sprintf("schema.%s.added", ac.Name),
					Column:    ac.Name,
					CheckType: "schema_drift",
					Severity:  "warn",
					Passed:    false,
					Actual:    ac.Type,
					Expected:  "not in contract",
					Message:   fmt.Sprintf("Unexpected column %q (%s) added in target", ac.Name, ac.Type),
				})
			}
		}
	}

	// Single aggregate scan for row count + all column-level assertions on existing columns.
	aggExprs := []string{`COUNT(*)`}
	scans := make([]contractColScan, 0, len(spec.Schema))

	for _, rule := range spec.Schema {
		ac, exists := actualMap[rule.Name]
		if !exists {
			continue
		}
		qc := quoteIdent(rule.Name)
		cs := contractColScan{
			rule:             rule,
			colType:          ac.Type,
			nullCountIdx:     -1,
			distinctCountIdx: -1,
			minIdx:           -1,
			maxIdx:           -1,
			invalidEnumIdx:   -1,
		}

		if rule.Required || rule.NullPctMax != nil {
			cs.nullCountIdx = len(aggExprs)
			aggExprs = append(aggExprs, fmt.Sprintf(`SUM(CASE WHEN %s IS NULL THEN 1 ELSE 0 END)`, qc))
		}
		if rule.Unique {
			cs.distinctCountIdx = len(aggExprs)
			aggExprs = append(aggExprs, fmt.Sprintf(`COUNT(DISTINCT %s)`, qc))
		}
		if strings.TrimSpace(rule.Min) != "" {
			cs.minIdx = len(aggExprs)
			aggExprs = append(aggExprs, fmt.Sprintf(`CAST(MIN(%s) AS VARCHAR)`, qc))
		}
		if strings.TrimSpace(rule.Max) != "" {
			cs.maxIdx = len(aggExprs)
			aggExprs = append(aggExprs, fmt.Sprintf(`CAST(MAX(%s) AS VARCHAR)`, qc))
		}
		if len(rule.AllowedValues) > 0 {
			literals := make([]string, len(rule.AllowedValues))
			for i, v := range rule.AllowedValues {
				literals[i] = quoteSQLLiteral(v)
			}
			cs.invalidEnumIdx = len(aggExprs)
			aggExprs = append(aggExprs, fmt.Sprintf(`SUM(CASE WHEN %s IS NOT NULL AND CAST(%s AS VARCHAR) NOT IN (%s) THEN 1 ELSE 0 END)`, qc, qc, strings.Join(literals, ", ")))
		}
		scans = append(scans, cs)
	}

	aggSQL := fmt.Sprintf(`SELECT %s FROM %s`, strings.Join(aggExprs, ", "), contractTargetView)
	scanDest := make([]any, len(aggExprs))
	scanPtrs := make([]any, len(aggExprs))
	for i := range scanDest {
		scanPtrs[i] = &scanDest[i]
	}
	if err := conn.QueryRowContext(ctx, aggSQL).Scan(scanPtrs...); err != nil {
		return ContractRunResult{}, fmt.Errorf("evaluating contract checks: %w", err)
	}

	rowCount, _ := parseContractInt64(formatCellString(normalizeValue(scanDest[0])))

	// Row count bounds checks.
	if spec.RowCount != nil {
		if spec.RowCount.Min != nil {
			passed := rowCount >= *spec.RowCount.Min
			checks = append(checks, ContractCheckResult{
				Name:      "rowCount.min",
				CheckType: "row_count",
				Severity:  "error",
				Passed:    passed,
				Actual:    strconv.FormatInt(rowCount, 10),
				Expected:  fmt.Sprintf(">= %d", *spec.RowCount.Min),
				Message:   passFailMsg(passed, fmt.Sprintf("Row count %d meets minimum %d", rowCount, *spec.RowCount.Min), fmt.Sprintf("Row count %d is below minimum %d", rowCount, *spec.RowCount.Min)),
			})
		}
		if spec.RowCount.Max != nil {
			passed := rowCount <= *spec.RowCount.Max
			checks = append(checks, ContractCheckResult{
				Name:      "rowCount.max",
				CheckType: "row_count",
				Severity:  "error",
				Passed:    passed,
				Actual:    strconv.FormatInt(rowCount, 10),
				Expected:  fmt.Sprintf("<= %d", *spec.RowCount.Max),
				Message:   passFailMsg(passed, fmt.Sprintf("Row count %d within maximum %d", rowCount, *spec.RowCount.Max), fmt.Sprintf("Row count %d exceeds maximum %d", rowCount, *spec.RowCount.Max)),
			})
		}
	}

	// Column-level checks.
	for _, cs := range scans {
		r := cs.rule
		var nullCount int64
		if cs.nullCountIdx >= 0 {
			nullCount, _ = parseContractInt64(formatCellString(normalizeValue(scanDest[cs.nullCountIdx])))
		}
		nonNullCount := rowCount - nullCount

		if r.Required {
			passed := nullCount == 0
			checks = append(checks, ContractCheckResult{
				Name:      fmt.Sprintf("%s.required", r.Name),
				Column:    r.Name,
				CheckType: "required",
				Severity:  "error",
				Passed:    passed,
				Actual:    fmt.Sprintf("%d nulls", nullCount),
				Expected:  "0 nulls",
				Message:   passFailMsg(passed, fmt.Sprintf("Column %q has no NULLs", r.Name), fmt.Sprintf("Column %q has %d NULL value(s)", r.Name, nullCount)),
			})
		}

		if r.NullPctMax != nil {
			var actualPct float64
			if rowCount > 0 {
				actualPct = float64(nullCount) / float64(rowCount) * 100.0
			}
			passed := actualPct <= *r.NullPctMax+1e-9
			checks = append(checks, ContractCheckResult{
				Name:      fmt.Sprintf("%s.nullPctMax", r.Name),
				Column:    r.Name,
				CheckType: "null_pct",
				Severity:  "error",
				Passed:    passed,
				Actual:    fmt.Sprintf("%.2f%%", actualPct),
				Expected:  fmt.Sprintf("<= %.2f%%", *r.NullPctMax),
				Message:   passFailMsg(passed, fmt.Sprintf("Column %q null rate %.2f%% within %.2f%%", r.Name, actualPct, *r.NullPctMax), fmt.Sprintf("Column %q null rate %.2f%% exceeds %.2f%%", r.Name, actualPct, *r.NullPctMax)),
			})
		}

		if r.Unique && cs.distinctCountIdx >= 0 {
			distinctCount, _ := parseContractInt64(formatCellString(normalizeValue(scanDest[cs.distinctCountIdx])))
			passed := distinctCount == nonNullCount
			checks = append(checks, ContractCheckResult{
				Name:      fmt.Sprintf("%s.unique", r.Name),
				Column:    r.Name,
				CheckType: "unique",
				Severity:  "error",
				Passed:    passed,
				Actual:    fmt.Sprintf("%d distinct / %d non-null", distinctCount, nonNullCount),
				Expected:  "all non-null values unique",
				Message:   passFailMsg(passed, fmt.Sprintf("Column %q is unique", r.Name), fmt.Sprintf("Column %q has %d duplicate value(s)", r.Name, nonNullCount-distinctCount)),
			})
		}

		if cs.minIdx >= 0 {
			actualMin := formatCellString(normalizeValue(scanDest[cs.minIdx]))
			passed := compareContractBound(actualMin, r.Min, cs.colType, true)
			checks = append(checks, ContractCheckResult{
				Name:      fmt.Sprintf("%s.min", r.Name),
				Column:    r.Name,
				CheckType: "min",
				Severity:  "error",
				Passed:    passed,
				Actual:    actualMin,
				Expected:  fmt.Sprintf(">= %s", r.Min),
				Message:   passFailMsg(passed, fmt.Sprintf("Column %q min %s >= %s", r.Name, actualMin, r.Min), fmt.Sprintf("Column %q min %s is below %s", r.Name, actualMin, r.Min)),
			})
		}

		if cs.maxIdx >= 0 {
			actualMax := formatCellString(normalizeValue(scanDest[cs.maxIdx]))
			passed := compareContractBound(actualMax, r.Max, cs.colType, false)
			checks = append(checks, ContractCheckResult{
				Name:      fmt.Sprintf("%s.max", r.Name),
				Column:    r.Name,
				CheckType: "max",
				Severity:  "error",
				Passed:    passed,
				Actual:    actualMax,
				Expected:  fmt.Sprintf("<= %s", r.Max),
				Message:   passFailMsg(passed, fmt.Sprintf("Column %q max %s <= %s", r.Name, actualMax, r.Max), fmt.Sprintf("Column %q max %s exceeds %s", r.Name, actualMax, r.Max)),
			})
		}

		if cs.invalidEnumIdx >= 0 {
			invalidCount, _ := parseContractInt64(formatCellString(normalizeValue(scanDest[cs.invalidEnumIdx])))
			passed := invalidCount == 0
			checks = append(checks, ContractCheckResult{
				Name:      fmt.Sprintf("%s.allowedValues", r.Name),
				Column:    r.Name,
				CheckType: "allowed_values",
				Severity:  "error",
				Passed:    passed,
				Actual:    fmt.Sprintf("%d disallowed", invalidCount),
				Expected:  fmt.Sprintf("in [%s]", strings.Join(r.AllowedValues, ", ")),
				Message:   passFailMsg(passed, fmt.Sprintf("Column %q values match allowed set", r.Name), fmt.Sprintf("Column %q has %d value(s) outside allowed set", r.Name, invalidCount)),
			})
		}
	}

	// Custom SQL quality rules.
	for _, q := range spec.Quality {
		sev := strings.ToLower(strings.TrimSpace(q.Severity))
		if sev == "" || sev == "error" {
			sev = "error"
		} else {
			sev = "warn"
		}
		ruleSQL := strings.ReplaceAll(strings.TrimRight(strings.TrimSpace(q.SQL), "; \t\n\r"), "{{target}}", contractTargetView)
		if e.SandboxEnabled {
			if err := ValidateUserSQL(ruleSQL); err != nil {
				return ContractRunResult{}, fmt.Errorf("quality rule %q rejected by sandbox: %w", q.Name, err)
			}
		}

		var failingRows int64
		countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM (%s) AS _contract_q`, ruleSQL)
		if err := conn.QueryRowContext(ctx, countQuery).Scan(&failingRows); err != nil {
			if isNullScanErr(err) {
				failingRows = 0
			} else {
				return ContractRunResult{}, fmt.Errorf("executing quality rule %q: %w", q.Name, err)
			}
		}
		passed := failingRows == 0
		checks = append(checks, ContractCheckResult{
			Name:      q.Name,
			CheckType: "quality_sql",
			Severity:  sev,
			Passed:    passed,
			Actual:    fmt.Sprintf("%d failing rows", failingRows),
			Expected:  "0 failing rows",
			Message:   passFailMsg(passed, fmt.Sprintf("Quality rule %q passed", q.Name), fmt.Sprintf("Quality rule %q returned %d failing row(s)", q.Name, failingRows)),
		})
	}

	errorCount := 0
	warnCount := 0
	for _, ch := range checks {
		if ch.Passed {
			continue
		}
		if ch.Severity == "warn" {
			warnCount++
		} else {
			errorCount++
		}
	}

	return ContractRunResult{
		Passed:         errorCount == 0,
		ErrorCount:     errorCount,
		WarnCount:      warnCount,
		RowCount:       rowCount,
		SchemaChanges:  schemaChanges,
		Checks:         checks,
		DriftSummary:   buildContractDriftSummary(schemaChanges, errorCount, warnCount),
		DurationMs:     time.Since(start).Milliseconds(),
		SourceWarnings: warnings,
	}, nil
}

func isNullScanErr(err error) bool {
	return err == sql.ErrNoRows
}

func passFailMsg(passed bool, okMsg, failMsg string) string {
	if passed {
		return okMsg
	}
	return failMsg
}

func compareContractBound(actual, expected, colType string, isMin bool) bool {
	if actual == "" || strings.EqualFold(actual, "null") {
		return true
	}
	if isNumericDuckType(colType) {
		af, aok := parseContractFloat(actual)
		ef, eok := parseContractFloat(expected)
		if aok && eok {
			if isMin {
				return af >= ef-1e-9
			}
			return af <= ef+1e-9
		}
	}
	if isMin {
		return actual >= expected
	}
	return actual <= expected
}

func buildContractDriftSummary(changes []DiffSchemaChange, errorCount, warnCount int) string {
	parts := make([]string, 0, 4)
	if len(changes) > 0 {
		added, removed, changed := 0, 0, 0
		for _, c := range changes {
			switch c.ChangeType {
			case "added":
				added++
			case "removed":
				removed++
			case "type_changed":
				changed++
			}
		}
		schemaParts := make([]string, 0, 3)
		if removed > 0 {
			schemaParts = append(schemaParts, fmt.Sprintf("%d missing", removed))
		}
		if changed > 0 {
			schemaParts = append(schemaParts, fmt.Sprintf("%d type changed", changed))
		}
		if added > 0 {
			schemaParts = append(schemaParts, fmt.Sprintf("%d added", added))
		}
		parts = append(parts, "schema drift ("+strings.Join(schemaParts, ", ")+")")
	}
	if errorCount == 0 && warnCount == 0 {
		return "No drift detected"
	}
	if errorCount > 0 {
		parts = append(parts, fmt.Sprintf("%d error(s)", errorCount))
	}
	if warnCount > 0 {
		parts = append(parts, fmt.Sprintf("%d warning(s)", warnCount))
	}
	return strings.Join(parts, "; ")
}
