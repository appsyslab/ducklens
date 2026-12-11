package duckengine

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// QueryProfile holds the parsed DuckDB JSON execution profile for a query.
type QueryProfile struct {
	QueryName     string              `json:"query_name,omitempty"`
	TotalTimeMs   float64             `json:"total_time_ms"`
	TotalRows     int64               `json:"total_rows"`
	OperatorCount int                 `json:"operator_count"`
	Root          *ProfileNode        `json:"root,omitempty"`
	Bottlenecks   []ProfileBottleneck `json:"bottlenecks"`
}

// ProfileNode represents one physical operator node in the DuckDB execution DAG.
type ProfileNode struct {
	ID           string            `json:"id"`
	OperatorName string            `json:"operator_name"`
	OperatorType string            `json:"operator_type,omitempty"`
	WallTimeMs   float64           `json:"wall_time_ms"`
	SelfTimeMs   float64           `json:"self_time_ms"`
	PctOfTotal   float64           `json:"pct_of_total"`
	Cardinality  int64             `json:"cardinality"`
	RowsScanned  int64             `json:"rows_scanned,omitempty"`
	ExtraInfo    map[string]string `json:"extra_info,omitempty"`
	Children     []ProfileNode     `json:"children,omitempty"`
}

// ProfileBottleneck is a flattened, ranked summary row for the profiler table.
type ProfileBottleneck struct {
	NodeID       string  `json:"node_id"`
	OperatorName string  `json:"operator_name"`
	SelfTimeMs   float64 `json:"self_time_ms"`
	WallTimeMs   float64 `json:"wall_time_ms"`
	PctOfTotal   float64 `json:"pct_of_total"`
	Cardinality  int64   `json:"cardinality"`
	ExtraSummary string  `json:"extra_summary,omitempty"`
}

// rawDuckQueryMeta mirrors the top-level "query" section in DuckDB v1.5+/v2 JSON profiles.
type rawDuckQueryMeta struct {
	SQL                   string  `json:"sql"`
	CPUTime               float64 `json:"cpu_time"`
	TotalTime             float64 `json:"total_time"`
	TotalIntermediateRows int64   `json:"total_intermediate_rows"`
	TotalRowsScanned      int64   `json:"total_rows_scanned"`
}

// rawDuckProfile mirrors DuckDB's JSON profiling output across 1.x and 2.x versions.
type rawDuckProfile struct {
	QueryName           string            `json:"query_name"`
	Name                string            `json:"name"`
	Type                string            `json:"type"`
	OperatorName        string            `json:"operator_name"`
	OperatorType        string            `json:"operator_type"`
	Latency             float64           `json:"latency"`
	CPUTime             float64           `json:"cpu_time"`
	Timing              float64           `json:"timing"`
	OperatorTiming      float64           `json:"operator_timing"`
	Cardinality         int64             `json:"cardinality"`
	OperatorCardinality int64             `json:"operator_cardinality"`
	IntermediateRows    int64             `json:"intermediate_rows"`
	RowsReturned        int64             `json:"rows_returned"`
	RowsScanned         int64             `json:"rows_scanned"`
	OperatorRowsScanned int64             `json:"operator_rows_scanned"`
	ExtraInfo           any               `json:"extra_info"`
	Children            []rawDuckProfile  `json:"children"`
	Operator            []rawDuckProfile  `json:"operator"`
	Query               *rawDuckQueryMeta `json:"query"`
}

// ParseDuckDBProfileJSON parses DuckDB's detailed JSON profiling output into a QueryProfile.
func ParseDuckDBProfileJSON(raw []byte) (*QueryProfile, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, fmt.Errorf("empty profile output")
	}

	var doc rawDuckProfile
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, fmt.Errorf("decoding duckdb profile json: %w", err)
	}

	// Normalize DuckDB v1.5+/v2 top-level "operator" + "query" format into doc.Children.
	isModernOperatorSchema := len(doc.Operator) > 0
	if isModernOperatorSchema && len(doc.Children) == 0 {
		doc.Children = doc.Operator
	}
	if doc.Query != nil {
		if doc.QueryName == "" && doc.Query.SQL != "" {
			doc.QueryName = doc.Query.SQL
		}
		if doc.Latency == 0 && doc.Query.TotalTime > 0 {
			doc.Latency = doc.Query.TotalTime
		}
		if doc.CPUTime == 0 && doc.Query.CPUTime > 0 {
			doc.CPUTime = doc.Query.CPUTime
		}
	}

	// If DuckDB emitted an empty/trivial object with no children and no operator name, treat as unprofiled.
	if len(doc.Children) == 0 && doc.OperatorName == "" && doc.Name == "" && doc.Latency == 0 && doc.CPUTime == 0 && doc.OperatorTiming == 0 && doc.Timing == 0 {
		return nil, fmt.Errorf("profile contains no operators")
	}

	seq := 0
	nextID := func() string {
		seq++
		return fmt.Sprintf("op_%d", seq)
	}

	var buildNode func(n rawDuckProfile) ProfileNode
	buildNode = func(n rawDuckProfile) ProfileNode {
		id := nextID()
		opName := strings.TrimSpace(n.OperatorName)
		if opName == "" {
			opName = strings.TrimSpace(n.Name)
		}
		opType := strings.TrimSpace(n.OperatorType)
		if opType == "" {
			opType = strings.TrimSpace(n.Type)
		}
		if opName == "" {
			opName = opType
		}
		if opName == "" {
			opName = "QUERY_ROOT"
		}

		children := make([]ProfileNode, 0, len(n.Children))
		var childWallSum float64
		for _, ch := range n.Children {
			built := buildNode(ch)
			childWallSum += built.WallTimeMs
			children = append(children, built)
		}

		var selfMs, wallMs float64
		switch {
		case n.OperatorTiming > 0:
			selfMs = n.OperatorTiming * 1000.0
			wallMs = selfMs + childWallSum
		case n.Timing > 0:
			tMs := n.Timing * 1000.0
			if isModernOperatorSchema {
				// In DuckDB's modern "operator" JSON schema, timing is each operator's self time.
				selfMs = tMs
				wallMs = selfMs + childWallSum
			} else if len(children) > 0 && tMs >= childWallSum {
				wallMs = tMs
				selfMs = math.Max(0, tMs-childWallSum)
			} else {
				selfMs = tMs
				wallMs = selfMs + childWallSum
			}
		case n.Latency > 0:
			wallMs = n.Latency * 1000.0
			selfMs = math.Max(0, wallMs-childWallSum)
		case n.CPUTime > 0:
			wallMs = n.CPUTime * 1000.0
			selfMs = math.Max(0, wallMs-childWallSum)
		default:
			selfMs = 0
			wallMs = childWallSum
		}

		card := n.OperatorCardinality
		if card == 0 {
			card = n.IntermediateRows
		}
		if card == 0 {
			card = n.Cardinality
		}
		if card == 0 && n.RowsReturned > 0 {
			card = n.RowsReturned
		}

		rowsScanned := n.OperatorRowsScanned
		if rowsScanned == 0 {
			rowsScanned = n.RowsScanned
		}

		return ProfileNode{
			ID:           id,
			OperatorName: opName,
			OperatorType: opType,
			WallTimeMs:   roundMs(wallMs),
			SelfTimeMs:   roundMs(selfMs),
			Cardinality:  card,
			RowsScanned:  rowsScanned,
			ExtraInfo:    normalizeExtraInfo(n.ExtraInfo),
			Children:     children,
		}
	}

	root := buildNode(doc)

	// If the top-level document is a wrapper ("QUERY_ROOT" / "Query" / matches QueryName) with a single child
	// and zero operator_timing, unwrap to the actual root operator for a cleaner DAG.
	queryName := strings.TrimSpace(doc.QueryName)
	if queryName == "" && doc.OperatorName == "" && doc.Name != "" && len(doc.Children) > 0 {
		queryName = strings.TrimSpace(doc.Name)
	}

	displayRoot := root
	if len(root.Children) == 1 && doc.OperatorName == "" && doc.OperatorType == "" {
		displayRoot = root.Children[0]
	}

	// Compute total time in ms. Prefer root latency if available, else cpu_time, else root wall time.
	totalTimeMs := 0.0
	switch {
	case doc.Latency > 0:
		totalTimeMs = doc.Latency * 1000.0
	case doc.CPUTime > 0:
		totalTimeMs = doc.CPUTime * 1000.0
	default:
		totalTimeMs = displayRoot.WallTimeMs
	}

	// Sum all self times in displayRoot as a denominator fallback if totalTimeMs is tiny/zero.
	var totalSelfMs float64
	var sumSelf func(n *ProfileNode)
	sumSelf = func(n *ProfileNode) {
		totalSelfMs += n.SelfTimeMs
		for i := range n.Children {
			sumSelf(&n.Children[i])
		}
	}
	sumSelf(&displayRoot)

	denom := totalTimeMs
	if totalSelfMs > denom {
		denom = totalSelfMs
	}
	if totalTimeMs == 0 && totalSelfMs > 0 {
		totalTimeMs = totalSelfMs
	}

	// Assign PctOfTotal and collect bottlenecks.
	bottlenecks := make([]ProfileBottleneck, 0)
	operatorCount := 0
	var finalize func(n *ProfileNode)
	finalize = func(n *ProfileNode) {
		operatorCount++
		if denom > 0 {
			pct := (n.SelfTimeMs / denom) * 100.0
			if pct > 100.0 {
				pct = 100.0
			}
			if pct < 0 {
				pct = 0
			}
			n.PctOfTotal = roundPct(pct)
		}
		bottlenecks = append(bottlenecks, ProfileBottleneck{
			NodeID:       n.ID,
			OperatorName: n.OperatorName,
			SelfTimeMs:   n.SelfTimeMs,
			WallTimeMs:   n.WallTimeMs,
			PctOfTotal:   n.PctOfTotal,
			Cardinality:  n.Cardinality,
			ExtraSummary: summarizeExtraInfo(n.ExtraInfo),
		})
		for i := range n.Children {
			finalize(&n.Children[i])
		}
	}
	finalize(&displayRoot)

	sort.Slice(bottlenecks, func(i, j int) bool {
		if bottlenecks[i].SelfTimeMs != bottlenecks[j].SelfTimeMs {
			return bottlenecks[i].SelfTimeMs > bottlenecks[j].SelfTimeMs
		}
		if bottlenecks[i].WallTimeMs != bottlenecks[j].WallTimeMs {
			return bottlenecks[i].WallTimeMs > bottlenecks[j].WallTimeMs
		}
		return bottlenecks[i].Cardinality > bottlenecks[j].Cardinality
	})

	totalRows := doc.RowsReturned
	if totalRows == 0 {
		totalRows = displayRoot.Cardinality
	}

	return &QueryProfile{
		QueryName:     queryName,
		TotalTimeMs:   roundMs(totalTimeMs),
		TotalRows:     totalRows,
		OperatorCount: operatorCount,
		Root:          &displayRoot,
		Bottlenecks:   bottlenecks,
	}, nil
}

func roundMs(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func roundPct(v float64) float64 {
	return math.Round(v*100) / 100
}

func normalizeExtraInfo(raw any) map[string]string {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil
		}
		return map[string]string{"Details": trimmed}
	case map[string]any:
		if len(v) == 0 {
			return nil
		}
		out := make(map[string]string, len(v))
		for k, val := range v {
			formatted := formatExtraValue(val)
			if formatted != "" {
				out[k] = formatted
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		formatted := formatExtraValue(v)
		if formatted == "" {
			return nil
		}
		return map[string]string{"Details": formatted}
	}
}

func formatExtraValue(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []any:
		parts := make([]string, 0, len(val))
		for _, item := range val {
			s := formatExtraValue(item)
			if s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func summarizeExtraInfo(info map[string]string) string {
	if len(info) == 0 {
		return ""
	}
	preferredKeys := []string{
		"Table",
		"Function",
		"Filters",
		"Conditions",
		"Join Type",
		"Groups",
		"Aggregates",
		"Order By",
		"Projections",
		"Estimated Cardinality",
		"Details",
	}
	parts := make([]string, 0, 3)
	used := make(map[string]bool, 3)
	for _, k := range preferredKeys {
		if val, ok := info[k]; ok && val != "" {
			parts = append(parts, fmt.Sprintf("%s: %s", k, truncateStr(val, 60)))
			used[k] = true
			if len(parts) >= 2 {
				break
			}
		}
	}
	if len(parts) == 0 {
		keys := make([]string, 0, len(info))
		for k := range info {
			if !used[k] {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s: %s", k, truncateStr(info[k], 60)))
			if len(parts) >= 2 {
				break
			}
		}
	}
	return strings.Join(parts, " · ")
}

func truncateStr(s string, maxLen int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-1] + "…"
}
