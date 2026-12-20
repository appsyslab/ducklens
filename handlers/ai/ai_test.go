package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/appsyslab/ducklens/duckengine"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(payload any) *http.Response {
	b, _ := json.Marshal(payload)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(b)),
	}
}

func TestValidateAIProviderURL(t *testing.T) {
	// Disabled when empty.
	if _, err := ValidateAIProviderURL(AIConfig{}); err == nil {
		t.Fatalf("expected empty provider to be rejected")
	}

	// Local Ollama defaults to loopback.
	p, err := ValidateAIProviderURL(AIConfig{Provider: "ollama"})
	if err != nil {
		t.Fatalf("expected default ollama config to pass: %v", err)
	}
	if p.BaseURL != DefaultOllamaURL || p.Model != DefaultOllamaModel {
		t.Fatalf("unexpected defaults: %+v", p)
	}

	// Local provider rejects non-loopback / metadata IPs.
	for _, bad := range []string{"http://169.254.169.254/latest/meta-data", "http://10.0.0.5:11434/v1", "https://example.com/v1"} {
		if _, err := ValidateAIProviderURL(AIConfig{Provider: "ollama", BaseURL: bad}); err == nil {
			t.Errorf("expected ollama URL %q to be rejected", bad)
		}
		if _, err := ValidateAIProviderURL(AIConfig{Provider: "llamacpp", BaseURL: bad}); err == nil {
			t.Errorf("expected llamacpp URL %q to be rejected", bad)
		}
	}

	// BYOK rejects HTTP, loopback, private IP, missing API key.
	if _, err := ValidateAIProviderURL(AIConfig{Provider: "byok", BaseURL: "http://api.openai.com/v1", APIKey: "sk-test", Model: "gpt-4o"}); err == nil {
		t.Errorf("expected HTTP BYOK URL to be rejected")
	}
	if _, err := ValidateAIProviderURL(AIConfig{Provider: "byok", BaseURL: "https://127.0.0.1:8443/v1", APIKey: "sk-test", Model: "gpt-4o"}); err == nil {
		t.Errorf("expected loopback BYOK URL to be rejected")
	}
	if _, err := ValidateAIProviderURL(AIConfig{Provider: "byok", BaseURL: "https://169.254.169.254/v1", APIKey: "sk-test", Model: "gpt-4o"}); err == nil {
		t.Errorf("expected metadata BYOK URL to be rejected")
	}
	if _, err := ValidateAIProviderURL(AIConfig{Provider: "byok", BaseURL: "https://10.0.0.1/v1", APIKey: "sk-test", Model: "gpt-4o"}); err == nil {
		t.Errorf("expected RFC1918 BYOK URL to be rejected")
	}
	if _, err := ValidateAIProviderURL(AIConfig{Provider: "byok", BaseURL: "https://api.example.com/v1", Model: "gpt-4o"}); err == nil {
		t.Errorf("expected BYOK without api_key to be rejected")
	}
}

func TestRunChatToolCallingLoop(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "sales.csv")
	if err := os.WriteFile(csvPath, []byte("category,amount\na,10\nb,20\n"), 0o600); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	eng := duckengine.NewWithOptions(duckengine.Options{QueryTimeout: 10 * time.Second})
	defer func() { _ = eng.Close() }()

	sc := duckengine.SessionContext{
		UserID: 1,
		Sources: []duckengine.SourceSpec{
			{Name: "sales", Path: csvPath, SourceType: "local", Format: "csv"},
		},
	}

	var calls int32
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := atomic.AddInt32(&calls, 1)
			if n == 1 {
				return jsonResponse(map[string]any{
					"choices": []any{
						map[string]any{
							"message": map[string]any{
								"role": "assistant",
								"tool_calls": []any{
									map[string]any{
										"id":   "call_1",
										"type": "function",
										"function": map[string]any{
											"name":      "describe_sources",
											"arguments": "{}",
										},
									},
									map[string]any{
										"id":   "call_2",
										"type": "function",
										"function": map[string]any{
											"name":      "create_chart",
											"arguments": `{"title":"Sales by Category","chart_type":"bar","x_column":"category","y_column":"amount","sql":"SELECT category, amount FROM sales ORDER BY category"}`,
										},
									},
								},
							},
						},
					},
				}), nil
			}
			return jsonResponse(map[string]any{
				"choices": []any{
					map[string]any{
						"message": map[string]any{
							"role":    "assistant",
							"content": "Here is your chart:\n```sql\nSELECT category, amount FROM sales ORDER BY category\n```",
						},
					},
				},
			}), nil
		}),
	}

	res, err := RunChat(context.Background(), client, eng, sc, AIChatRequest{
		Config: AIConfig{
			Provider: "ollama",
			BaseURL:  "http://127.0.0.1:11434/v1",
			Model:    "llama3.1",
		},
		Messages: []AIChatMessage{{Role: "user", Content: "Chart sales by category"}},
	})
	if err != nil {
		t.Fatalf("RunChat failed: %v", err)
	}
	if len(res.ToolCalls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(res.ToolCalls))
	}
	if res.Chart == nil || res.Chart.ChartType != "bar" {
		t.Fatalf("expected bar chart spec, got %+v", res.Chart)
	}
	if !strings.Contains(res.SuggestedSQL, "SELECT category, amount FROM sales") {
		t.Fatalf("expected suggested SQL, got %q", res.SuggestedSQL)
	}
}

func TestRunFixSQL(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(map[string]any{
				"choices": []any{
					map[string]any{
						"message": map[string]any{
							"role":    "assistant",
							"content": "Column `amnt` should be `amount`.\n```sql\nSELECT amount FROM sales\n```",
						},
					},
				},
			}), nil
		}),
	}

	res, err := RunFixSQL(context.Background(), client, nil, duckengine.SessionContext{}, AIFixSQLRequest{
		Config:       AIConfig{Provider: "llamacpp", BaseURL: "http://127.0.0.1:8080/v1"},
		SQL:          "SELECT amnt FROM sales",
		ErrorMessage: "Binder Error: Referenced column \"amnt\" not found",
	})
	if err != nil {
		t.Fatalf("RunFixSQL failed: %v", err)
	}
	if res.SuggestedSQL != "SELECT amount FROM sales" {
		t.Fatalf("unexpected suggested SQL: %q", res.SuggestedSQL)
	}
	if !strings.Contains(res.Explanation, "amnt") {
		t.Fatalf("unexpected explanation: %q", res.Explanation)
	}
}
