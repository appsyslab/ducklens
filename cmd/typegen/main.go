package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/handlers/ai"
	"github.com/appsyslab/ducklens/handlers/observability"
	"github.com/appsyslab/ducklens/handlers/workbench"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/pykernel"
	"github.com/appsyslab/ducklens/telemetry"
)

type namedType struct {
	TSName string
	GoType reflect.Type
}

var registry = []namedType{
	{"User", reflect.TypeOf(models.User{})},
	{"Workspace", reflect.TypeOf(models.Workspace{})},
	{"SavedQuery", reflect.TypeOf(models.SavedQuery{})},
	{"Visualization", reflect.TypeOf(models.Visualization{})},
	{"Notebook", reflect.TypeOf(models.Notebook{})},
	{"DataDiff", reflect.TypeOf(models.DataDiff{})},
	{"Contract", reflect.TypeOf(models.Contract{})},
	{"ContractRun", reflect.TypeOf(models.ContractRun{})},
	{"DataSource", reflect.TypeOf(models.DataSource{})},
	{"S3Profile", reflect.TypeOf(models.S3Profile{})},
	{"UCConnection", reflect.TypeOf(models.UCConnection{})},
	{"QueryHistoryItem", reflect.TypeOf(models.QueryHistory{})},
	{"UCTableInfo", reflect.TypeOf(duckengine.UCTableInfo{})},
	{"ColumnInfo", reflect.TypeOf(duckengine.ColumnInfo{})},
	{"WorkspaceTableInfo", reflect.TypeOf(duckengine.WorkspaceTableInfo{})},
	{"AttachedDBTableInfo", reflect.TypeOf(duckengine.AttachedDBTableInfo{})},
	{"QueryParam", reflect.TypeOf(duckengine.QueryParam{})},
	{"ProfileNode", reflect.TypeOf(duckengine.ProfileNode{})},
	{"ProfileBottleneck", reflect.TypeOf(duckengine.ProfileBottleneck{})},
	{"QueryProfile", reflect.TypeOf(duckengine.QueryProfile{})},
	{"SourceWarning", reflect.TypeOf(duckengine.SourceWarning{})},
	{"QueryResult", reflect.TypeOf(duckengine.QueryResult{})},
	{"HistogramBin", reflect.TypeOf(duckengine.HistogramBin{})},
	{"TopValue", reflect.TypeOf(duckengine.TopValue{})},
	{"SummaryColumn", reflect.TypeOf(duckengine.SummaryColumn{})},
	{"SummaryResult", reflect.TypeOf(duckengine.SummaryResult{})},
	{"DiffTarget", reflect.TypeOf(duckengine.DiffTarget{})},
	{"DiffRequest", reflect.TypeOf(duckengine.DiffRequest{})},
	{"DiffSchemaChange", reflect.TypeOf(duckengine.DiffSchemaChange{})},
	{"DiffCellSample", reflect.TypeOf(duckengine.DiffCellSample{})},
	{"DiffColumnStat", reflect.TypeOf(duckengine.DiffColumnStat{})},
	{"DiffResult", reflect.TypeOf(duckengine.DiffResult{})},
	{"ContractDataset", reflect.TypeOf(duckengine.ContractDataset{})},
	{"ContractRowCountRule", reflect.TypeOf(duckengine.ContractRowCountRule{})},
	{"ContractColumnRule", reflect.TypeOf(duckengine.ContractColumnRule{})},
	{"ContractQualityRule", reflect.TypeOf(duckengine.ContractQualityRule{})},
	{"ContractSpec", reflect.TypeOf(duckengine.ContractSpec{})},
	{"ContractCheckResult", reflect.TypeOf(duckengine.ContractCheckResult{})},
	{"ContractRunResult", reflect.TypeOf(duckengine.ContractRunResult{})},
	{"AIToolCallRecord", reflect.TypeOf(duckengine.AIToolCallRecord{})},
	{"AIChartSpec", reflect.TypeOf(duckengine.AIChartSpec{})},
	{"AISourceDescription", reflect.TypeOf(duckengine.AISourceDescription{})},
	{"AIConfig", reflect.TypeOf(ai.AIConfig{})},
	{"AIChatMessage", reflect.TypeOf(ai.AIChatMessage{})},
	{"AIChatRequest", reflect.TypeOf(ai.AIChatRequest{})},
	{"AIFixSQLRequest", reflect.TypeOf(ai.AIFixSQLRequest{})},
	{"AIChatResponse", reflect.TypeOf(ai.AIChatResponse{})},
	{"StorageStats", reflect.TypeOf(duckengine.StorageStats{})},
	{"OtelConfigSnapshot", reflect.TypeOf(telemetry.OtelConfigSnapshot{})},
	{"TelemetryStats", reflect.TypeOf(telemetry.TelemetryStats{})},
	{"TelemetryEvent", reflect.TypeOf(telemetry.TelemetryEvent{})},
	{"TelemetrySnapshot", reflect.TypeOf(telemetry.TelemetrySnapshot{})},
	{"InstalledPackage", reflect.TypeOf(pykernel.InstalledPackage{})},
	{"PythonEnvStatus", reflect.TypeOf(pykernel.PythonEnvStatus{})},
	{"WorkbenchPageProps", reflect.TypeOf(workbench.WorkbenchPage{})},
	{"ObservabilityPageProps", reflect.TypeOf(observability.ObservabilityPage{})},
}

// Narrow string-union refinements for fields with known finite values.
var unionOverrides = map[string]string{
	"Visualization.chart_type": "'bar' | 'stacked_bar' | 'line' | 'multi_line' | 'area' | 'scatter' | 'kpi'",
	"DataSource.source_type":   "'local' | 's3'",
	"DataSource.format":        "'parquet' | 'csv' | 'delta' | 'iceberg' | 'json' | 'xlsx' | 'duckdb' | 'sqlite'",
	"S3Profile.auth_type":      "'credential_chain' | 'keys' | 'anonymous'",
	"S3Profile.url_style":      "'vhost' | 'path'",
	"QueryHistoryItem.status":  "'ok' | 'error'",
	"StorageStats.mode":        "'local' | 'memory' | (string & {})",
	"WorkspaceTableInfo.type":  "'TABLE' | 'VIEW'",
	"AttachedDBTableInfo.type": "'TABLE' | 'VIEW'",
	"QueryParam.type":                "'string' | 'number' | 'boolean' | 'date' | 'identifier'",
	"DiffTarget.kind":                "'source' | 'uc' | 'workspace_table' | 'sql'",
	"DiffSchemaChange.change_type":   "'added' | 'removed' | 'type_changed'",
	"Contract.last_status":           "'' | 'passed' | 'failed' | 'warn'",
	"ContractRun.status":             "'passed' | 'failed' | 'warn'",
	"ContractCheckResult.severity":   "'error' | 'warn'",
	"ContractQualityRule.severity":   "'error' | 'warn'",
	"AIConfig.provider":              "'ollama' | 'llamacpp' | 'byok'",
	"AIChatMessage.role":             "'user' | 'assistant'",
	"AIChartSpec.chart_type":         "'bar' | 'stacked_bar' | 'line' | 'multi_line' | 'area' | 'scatter' | 'kpi'",
}

func main() {
	known := make(map[reflect.Type]string, len(registry))
	for _, entry := range registry {
		known[entry.GoType] = entry.TSName
	}

	var buf bytes.Buffer
	buf.WriteString("// Code generated by cmd/typegen from Go models and inertia.Page structs; DO NOT EDIT.\n")
	buf.WriteString("// Run `go generate ./...` or `npm run types:gen` to regenerate.\n\n")

	for _, entry := range registry {
		writeInterface(&buf, entry.TSName, entry.GoType, known)
	}

	outPath := filepath.Join("resources", "js", "types.generated.ts")
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "typegen: writing %s: %v\n", outPath, err)
		os.Exit(1)
	}
	fmt.Printf("typegen: wrote %s (%d interfaces)\n", outPath, len(registry))
}

func writeInterface(buf *bytes.Buffer, tsName string, t reflect.Type, known map[reflect.Type]string) {
	fmt.Fprintf(buf, "export interface %s {\n", tsName)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts := parseJSONTag(f.Name, tag)
		if name == "" {
			continue
		}
		optional := ""
		if strings.Contains(opts, "omitempty") {
			optional = "?"
		}
		tsType := goToTS(f.Type, known)
		if override, ok := unionOverrides[tsName+"."+name]; ok {
			tsType = override
		}
		fmt.Fprintf(buf, "  %s%s: %s;\n", name, optional, tsType)
	}
	buf.WriteString("}\n\n")
}

func parseJSONTag(fieldName, tag string) (string, string) {
	if tag == "" {
		return fieldName, ""
	}
	parts := strings.Split(tag, ",")
	name := parts[0]
	if name == "" {
		name = fieldName
	}
	opts := ""
	if len(parts) > 1 {
		opts = strings.Join(parts[1:], ",")
	}
	return name, opts
}

var timeType = reflect.TypeOf(time.Time{})

func goToTS(t reflect.Type, known map[reflect.Type]string) string {
	if t == timeType {
		return "string"
	}
	if tsName, ok := known[t]; ok {
		return tsName
	}

	switch t.Kind() {
	case reflect.Pointer:
		inner := goToTS(t.Elem(), known)
		return inner + " | null"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		elem := goToTS(t.Elem(), known)
		if strings.Contains(elem, " | ") {
			return "(" + elem + ")[]"
		}
		return elem + "[]"
	case reflect.Map:
		return fmt.Sprintf("Record<%s, %s>", goToTS(t.Key(), known), goToTS(t.Elem(), known))
	case reflect.Interface:
		return "unknown"
	default:
		return "unknown"
	}
}
