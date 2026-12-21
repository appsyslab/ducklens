package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/appsyslab/ducklens/actions"
	"github.com/appsyslab/ducklens/duckengine"
	"github.com/appsyslab/ducklens/models"
	"github.com/appsyslab/ducklens/policies"
	"github.com/appsyslab/ducklens/services"
)

const (
	DefaultOllamaURL   = "http://127.0.0.1:11434/v1"
	DefaultLlamaCppURL = "http://127.0.0.1:8080/v1"
	DefaultOllamaModel = "llama3.1"
	DefaultLlamaModel  = "local-model"
	maxToolIterations  = 4
	maxResponseBytes   = 4 << 20
	aiRequestTimeout   = 60 * time.Second
)

// AIConfig holds opt-in, per-request provider settings supplied by the user.
// No credentials are stored on disk or logged by the backend.
type AIConfig struct {
	Provider     string `json:"provider"` // "ollama" | "llamacpp" | "byok"
	BaseURL      string `json:"base_url,omitempty"`
	Model        string `json:"model,omitempty"`
	APIKey       string `json:"api_key,omitempty"`
	AllowRowData bool   `json:"allow_row_data,omitempty"`
}

// AIChatMessage represents a single user or assistant message in the conversation.
type AIChatMessage struct {
	Role    string `json:"role"` // "user" | "assistant"
	Content string `json:"content"`
}

// AIChatRequest is the JSON payload for POST /workspaces/{workspace}/ai/chat.
type AIChatRequest struct {
	Config    AIConfig        `json:"config"`
	Messages  []AIChatMessage `json:"messages"`
	ActiveSQL string          `json:"active_sql,omitempty"`
	LastError string          `json:"last_error,omitempty"`
}

// AIFixSQLRequest is the JSON payload for POST /workspaces/{workspace}/ai/fix-sql.
type AIFixSQLRequest struct {
	Config       AIConfig `json:"config"`
	SQL          string   `json:"sql"`
	ErrorMessage string   `json:"error_message"`
}

// AIChatResponse is returned by both chat and fix-sql endpoints.
type AIChatResponse struct {
	Reply        string                        `json:"reply"`
	ToolCalls    []duckengine.AIToolCallRecord `json:"tool_calls,omitempty"`
	SuggestedSQL string                        `json:"suggested_sql,omitempty"`
	Chart        *duckengine.AIChartSpec       `json:"chart,omitempty"`
	Explanation  string                        `json:"explanation,omitempty"`
	Provider     string                        `json:"provider"`
	Model        string                        `json:"model"`
}

type resolvedProvider struct {
	Provider     string
	BaseURL      string
	Model        string
	APIKey       string
	AllowRowData bool
}

// ValidateAIProviderURL validates the provider configuration and enforces SSRF guards.
// Local providers ("ollama", "llamacpp") are strictly restricted to loopback hosts.
// External BYOK providers must use HTTPS and cannot target private, loopback, or metadata IPs.
func ValidateAIProviderURL(cfg AIConfig) (resolvedProvider, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		return resolvedProvider{}, fmt.Errorf("AI analyst is disabled until a provider (ollama, llamacpp, or byok) is selected")
	}

	rawURL := strings.TrimSpace(cfg.BaseURL)
	modelName := strings.TrimSpace(cfg.Model)
	apiKey := strings.TrimSpace(cfg.APIKey)

	switch provider {
	case "ollama":
		if rawURL == "" {
			rawURL = DefaultOllamaURL
		}
		if modelName == "" {
			modelName = DefaultOllamaModel
		}
		if err := validateLoopbackURL(rawURL); err != nil {
			return resolvedProvider{}, fmt.Errorf("invalid ollama base_url: %w", err)
		}
	case "llamacpp":
		if rawURL == "" {
			rawURL = DefaultLlamaCppURL
		}
		if modelName == "" {
			modelName = DefaultLlamaModel
		}
		if err := validateLoopbackURL(rawURL); err != nil {
			return resolvedProvider{}, fmt.Errorf("invalid llamacpp base_url: %w", err)
		}
	case "byok":
		if rawURL == "" {
			return resolvedProvider{}, fmt.Errorf("BYOK provider requires an https:// base_url")
		}
		if apiKey == "" {
			return resolvedProvider{}, fmt.Errorf("BYOK provider requires an api_key")
		}
		if modelName == "" {
			return resolvedProvider{}, fmt.Errorf("BYOK provider requires a model name")
		}
		if err := services.ValidateExternalURL(rawURL, false, false); err != nil {
			return resolvedProvider{}, fmt.Errorf("invalid BYOK base_url: %w", err)
		}
	default:
		return resolvedProvider{}, fmt.Errorf("unsupported AI provider %q (expected ollama, llamacpp, or byok)", cfg.Provider)
	}

	return resolvedProvider{
		Provider:     provider,
		BaseURL:      strings.TrimRight(rawURL, "/"),
		Model:        modelName,
		APIKey:       apiKey,
		AllowRowData: cfg.AllowRowData,
	}, nil
}

func validateLoopbackURL(rawURL string) error {
	if err := services.ValidateExternalURL(rawURL, true, true); err != nil {
		return err
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	if !services.IsLoopbackHost(u.Hostname()) {
		return fmt.Errorf("local provider host %q must be loopback (127.0.0.1, localhost, or ::1)", u.Hostname())
	}
	return nil
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
}

type openAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openAIRequest struct {
	Model    string          `json:"model"`
	Messages []openAIMessage `json:"messages"`
	Tools    []any           `json:"tools,omitempty"`
}

type openAIResponse struct {
	Choices []struct {
		Message openAIMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func analystToolsSpec() []any {
	return []any{
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "describe_sources",
				"description": "List available DuckLens data sources and workspace tables with their column names and types (no row data).",
				"parameters": map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "summarize_source",
				"description": "Compute summary statistics (null %, cardinality, counts, types) for a data source or workspace table.",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"target_type":    map[string]any{"type": "string", "enum": []string{"source", "workspace_table"}},
						"name":           map[string]any{"type": "string"},
						"schema":         map[string]any{"type": "string"},
						"sample_percent": map[string]any{"type": "integer"},
					},
					"required": []string{"name"},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "run_sql",
				"description": "Execute a single read-only DuckDB SQL query with bounded row output (max 200 rows).",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"sql":      map[string]any{"type": "string"},
						"max_rows": map[string]any{"type": "integer"},
					},
					"required": []string{"sql"},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "create_chart",
				"description": "Run a read-only aggregation query and return a structured chart spec compatible with the DuckLens ChartRenderer.",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"title":      map[string]any{"type": "string"},
						"chart_type": map[string]any{"type": "string", "enum": []string{"bar", "line", "area", "scatter", "kpi"}},
						"x_column":   map[string]any{"type": "string"},
						"y_column":   map[string]any{"type": "string"},
						"sql":        map[string]any{"type": "string"},
					},
					"required": []string{"title", "chart_type", "sql"},
				},
			},
		},
	}
}

var sqlFenceRe = regexp.MustCompile("(?is)```(?:sql)?\\s*(.*?)\\s*```")

func extractSQLBlock(text string) string {
	matches := sqlFenceRe.FindStringSubmatch(text)
	if len(matches) >= 2 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

func messageText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	return ""
}

var defaultHTTPClient = &http.Client{
	Timeout: aiRequestTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return fmt.Errorf("AI provider redirects are not allowed")
	},
}

func callOpenAICompat(ctx context.Context, client *http.Client, p resolvedProvider, reqBody openAIRequest) (*openAIResponse, error) {
	if client == nil {
		client = defaultHTTPClient
	}
	endpoint := p.BaseURL + "/chat/completions"
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("encode AI request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build AI request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.APIKey)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("AI provider request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read AI response: %w", err)
	}

	var parsed openAIResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("AI provider returned HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("invalid AI provider JSON response: %w", err)
	}
	if resp.StatusCode >= 400 {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return nil, fmt.Errorf("AI provider error (%d): %s", resp.StatusCode, parsed.Error.Message)
		}
		return nil, fmt.Errorf("AI provider returned HTTP %d", resp.StatusCode)
	}
	return &parsed, nil
}

// RunChat executes a conversational AI analyst turn with bounded tool calls.
func RunChat(ctx context.Context, client *http.Client, eng *duckengine.Engine, sc duckengine.SessionContext, req AIChatRequest) (*AIChatResponse, error) {
	p, err := ValidateAIProviderURL(req.Config)
	if err != nil {
		return nil, err
	}
	if len(req.Messages) == 0 {
		return nil, fmt.Errorf("at least one chat message is required")
	}

	systemParts := []string{
		"You are DuckLens AI Analyst, a concise DuckDB SQL assistant.",
		"Use the provided tools (describe_sources, summarize_source, run_sql, create_chart) to inspect schemas and answer questions accurately.",
		"Always generate valid DuckDB SQL. Put any suggested SQL inside a fenced ```sql``` block.",
	}
	if !p.AllowRowData {
		systemParts = append(systemParts, "Privacy mode is active: raw row data is withheld from tool outputs.")
	}
	if trimmed := strings.TrimSpace(req.ActiveSQL); trimmed != "" {
		systemParts = append(systemParts, "Active editor SQL:\n```sql\n"+trimmed+"\n```")
	}
	if trimmed := strings.TrimSpace(req.LastError); trimmed != "" {
		systemParts = append(systemParts, "Most recent SQL error:\n"+trimmed)
	}

	msgs := make([]openAIMessage, 0, len(req.Messages)+4)
	msgs = append(msgs, openAIMessage{Role: "system", Content: strings.Join(systemParts, "\n\n")})
	for _, m := range req.Messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		msgs = append(msgs, openAIMessage{Role: role, Content: m.Content})
	}

	var trace []duckengine.AIToolCallRecord
	var latestChart *duckengine.AIChartSpec
	var latestSQL string
	tools := analystToolsSpec()

	for iter := 0; iter < maxToolIterations; iter++ {
		resp, err := callOpenAICompat(ctx, client, p, openAIRequest{
			Model:    p.Model,
			Messages: msgs,
			Tools:    tools,
		})
		if err != nil {
			return nil, err
		}
		if len(resp.Choices) == 0 {
			return nil, fmt.Errorf("AI provider returned no choices")
		}

		assistantMsg := resp.Choices[0].Message
		if len(assistantMsg.ToolCalls) == 0 {
			reply := messageText(assistantMsg.Content)
			if extracted := extractSQLBlock(reply); extracted != "" {
				latestSQL = extracted
			}
			return &AIChatResponse{
				Reply:        reply,
				ToolCalls:    trace,
				SuggestedSQL: latestSQL,
				Chart:        latestChart,
				Provider:     p.Provider,
				Model:        p.Model,
			}, nil
		}

		msgs = append(msgs, assistantMsg)
		for _, tc := range assistantMsg.ToolCalls {
			rec := duckengine.AIToolCallRecord{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			}

			if tc.Function.Name == "run_sql" || tc.Function.Name == "create_chart" {
				var sqlArg struct {
					SQL string `json:"sql"`
				}
				if json.Unmarshal([]byte(tc.Function.Arguments), &sqlArg) == nil && strings.TrimSpace(sqlArg.SQL) != "" {
					latestSQL = strings.TrimSpace(sqlArg.SQL)
				}
			}

			resJSON, chart, toolErr := duckengine.ExecuteAITool(ctx, eng, sc, tc.Function.Name, tc.Function.Arguments, p.AllowRowData)
			if toolErr != nil {
				rec.Error = toolErr.Error()
				resJSON = fmt.Sprintf(`{"error":%q}`, toolErr.Error())
			} else {
				rec.ResultJSON = resJSON
			}
			if chart != nil {
				latestChart = chart
				if chart.SQL != "" {
					latestSQL = chart.SQL
				}
			}
			trace = append(trace, rec)
			msgs = append(msgs, openAIMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    resJSON,
			})
		}
	}

	return &AIChatResponse{
		Reply:        "Reached maximum tool-call iterations. You can refine your prompt or apply the suggested SQL below.",
		ToolCalls:    trace,
		SuggestedSQL: latestSQL,
		Chart:        latestChart,
		Provider:     p.Provider,
		Model:        p.Model,
	}, nil
}

// RunFixSQL asks the configured provider to repair a failing DuckDB query using schema metadata only.
func RunFixSQL(ctx context.Context, client *http.Client, eng *duckengine.Engine, sc duckengine.SessionContext, req AIFixSQLRequest) (*AIChatResponse, error) {
	p, err := ValidateAIProviderURL(req.Config)
	if err != nil {
		return nil, err
	}
	// Never send row data in fix-sql mode.
	p.AllowRowData = false

	rawSQL := strings.TrimSpace(req.SQL)
	errMsg := strings.TrimSpace(req.ErrorMessage)
	if rawSQL == "" {
		return nil, fmt.Errorf("sql is required")
	}
	if errMsg == "" {
		return nil, fmt.Errorf("error_message is required")
	}

	var schemaContext string
	if eng != nil {
		if sources, err := eng.AIDescribeSources(ctx, sc); err == nil && len(sources) > 0 {
			if b, err := json.Marshal(sources); err == nil {
				schemaContext = "\n\nAvailable schema metadata (no row data):\n" + string(b)
			}
		}
	}

	prompt := fmt.Sprintf(
		"Fix the following DuckDB SQL query that failed with an error.\nReturn a brief explanation followed by the corrected SQL in a single ```sql``` code block.\n\nQuery:\n```sql\n%s\n```\n\nError:\n%s%s",
		rawSQL, errMsg, schemaContext,
	)

	resp, err := callOpenAICompat(ctx, client, p, openAIRequest{
		Model: p.Model,
		Messages: []openAIMessage{
			{Role: "system", Content: "You are a DuckDB SQL debugging assistant. Respond with a concise explanation and one fenced ```sql``` block containing the corrected query."},
			{Role: "user", Content: prompt},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("AI provider returned no choices")
	}

	reply := messageText(resp.Choices[0].Message.Content)
	suggested := extractSQLBlock(reply)
	explanation := strings.TrimSpace(sqlFenceRe.ReplaceAllString(reply, ""))

	return &AIChatResponse{
		Reply:        reply,
		SuggestedSQL: suggested,
		Explanation:  explanation,
		Provider:     p.Provider,
		Model:        p.Model,
	}, nil
}

// Chat handles POST /workspaces/{workspace}/ai/chat.
func Chat(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	var req AIChatRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		return web.JSON(map[string]any{"error": "invalid request body"}).WithStatus(http.StatusBadRequest)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	sc.WorkspaceID = ws.ID

	res, err := RunChat(r, nil, services.From(r).DuckDB, sc, req)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.JSON(res)
}

// FixSQL handles POST /workspaces/{workspace}/ai/fix-sql.
func FixSQL(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ws, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.AccessWorkspace(&ws)); err != nil {
		return web.Fail(err)
	}

	var req AIFixSQLRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		return web.JSON(map[string]any{"error": "invalid request body"}).WithStatus(http.StatusBadRequest)
	}

	sc, err := actions.LoadUserContext(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	sc.WorkspaceID = ws.ID

	res, err := RunFixSQL(r, nil, services.From(r).DuckDB, sc, req)
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.JSON(res)
}
