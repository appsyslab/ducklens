package telemetry

import (
	"context"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/trace"
)

const maxStoredEvents = 100

type OtelConfigSnapshot struct {
	ServiceName          string `json:"service_name"`
	OTLPEndpoint         string `json:"otlp_endpoint"`
	OTLPTracesEndpoint   string `json:"otlp_traces_endpoint"`
	SDKDisabled          bool   `json:"sdk_disabled"`
	ExporterActive       bool   `json:"exporter_active"`
	Sampler              string `json:"sampler"`
	SamplerArg           string `json:"sampler_arg"`
	ResourceAttributes   string `json:"resource_attributes"`
	LogLevel             string `json:"log_level"`
	LogFormat            string `json:"log_format"`
	LogChannel           string `json:"log_channel"`
	SlowQueryThresholdMs int64  `json:"slow_query_threshold_ms"`
	AppEnv               string `json:"app_env"`
	GoVersion            string `json:"go_version"`
	UptimeSeconds        int64  `json:"uptime_seconds"`
}

type TelemetryStats struct {
	TotalQueries      int64 `json:"total_queries"`
	SlowQueries       int64 `json:"slow_queries"`
	QueryErrors       int64 `json:"query_errors"`
	ExtensionFailures int64 `json:"extension_failures"`
	KernelRestarts    int64 `json:"kernel_restarts"`
	AvgQueryMs        int64 `json:"avg_query_ms"`
	MaxQueryMs        int64 `json:"max_query_ms"`
	ActiveKernels     int   `json:"active_kernels"`
}

type TelemetryEvent struct {
	ID         int64             `json:"id"`
	Timestamp  string            `json:"timestamp"`
	Kind       string            `json:"kind"`
	Severity   string            `json:"severity"`
	Summary    string            `json:"summary"`
	DurationMs int64             `json:"duration_ms"`
	TraceID    string            `json:"trace_id"`
	SpanID     string            `json:"span_id"`
	Attributes map[string]string `json:"attributes"`
}

type TelemetrySnapshot struct {
	Config OtelConfigSnapshot `json:"config"`
	Stats  TelemetryStats     `json:"stats"`
	Events []TelemetryEvent   `json:"events"`
}

type EnvConfig struct {
	AppName              string
	AppEnv               string
	SlowQueryThresholdMs int64
	ServiceName          string
	OTLPEndpoint         string
	OTLPTracesEndpoint   string
	SDKDisabled          bool
	Sampler              string
	SamplerArg           string
	ResourceAttributes   string
	LogLevel             string
	LogFormat            string
	LogChannel           string
}

type Recorder struct {
	startedAt            time.Time
	slowQueryThresholdMs int64
	envCfg               EnvConfig

	mu                sync.RWMutex
	nextID            atomic.Int64
	totalQueries      int64
	totalQueryMs      int64
	maxQueryMs        int64
	slowQueries       int64
	queryErrors       int64
	extensionFailures int64
	kernelRestarts    int64
	events            []TelemetryEvent
}

func NewRecorder(appName, appEnv string, slowQueryThresholdMs int64) *Recorder {
	return NewRecorderWithEnv(EnvConfig{
		AppName:              appName,
		AppEnv:               appEnv,
		SlowQueryThresholdMs: slowQueryThresholdMs,
	})
}

func NewRecorderWithEnv(cfg EnvConfig) *Recorder {
	if cfg.SlowQueryThresholdMs <= 0 {
		cfg.SlowQueryThresholdMs = 250
	}
	return &Recorder{
		startedAt:            time.Now().UTC(),
		slowQueryThresholdMs: cfg.SlowQueryThresholdMs,
		envCfg:               cfg,
		events:               make([]TelemetryEvent, 0, maxStoredEvents),
	}
}

func (r *Recorder) SlowQueryThresholdMs() int64 {
	if r == nil {
		return 250
	}
	return r.slowQueryThresholdMs
}

func (r *Recorder) RecordQuery(ctx context.Context, op string, sqlText string, durationMs int64, rowCount int, err error) {
	if r == nil {
		return
	}
	preview := truncateSQL(sqlText, 180)
	traceID, spanID := extractTraceIDs(ctx)

	r.mu.Lock()
	r.totalQueries++
	r.totalQueryMs += durationMs
	if durationMs > r.maxQueryMs {
		r.maxQueryMs = durationMs
	}
	isSlow := durationMs >= r.slowQueryThresholdMs
	if isSlow {
		r.slowQueries++
	}
	if err != nil {
		r.queryErrors++
	}
	r.mu.Unlock()

	if err != nil {
		slog.ErrorContext(ctx, "DuckDB query failed.",
			"op", op,
			"duration_ms", durationMs,
			"sql_preview", preview,
			"error", err.Error(),
		)
		r.appendEvent(TelemetryEvent{
			ID:         r.nextID.Add(1),
			Timestamp:  time.Now().UTC().Format(time.RFC3339),
			Kind:       "query_error",
			Severity:   "error",
			Summary:    preview,
			DurationMs: durationMs,
			TraceID:    traceID,
			SpanID:     spanID,
			Attributes: map[string]string{
				"op":    op,
				"error": truncateSQL(err.Error(), 240),
			},
		})
		return
	}

	if isSlow {
		slog.WarnContext(ctx, "Slow DuckDB query detected.",
			"op", op,
			"duration_ms", durationMs,
			"threshold_ms", r.slowQueryThresholdMs,
			"row_count", rowCount,
			"sql_preview", preview,
		)
		r.appendEvent(TelemetryEvent{
			ID:         r.nextID.Add(1),
			Timestamp:  time.Now().UTC().Format(time.RFC3339),
			Kind:       "slow_query",
			Severity:   "warn",
			Summary:    preview,
			DurationMs: durationMs,
			TraceID:    traceID,
			SpanID:     spanID,
			Attributes: map[string]string{
				"op":        op,
				"row_count": intToString(rowCount),
			},
		})
	}
}

func (r *Recorder) RecordExtensionError(ctx context.Context, extension string, err error) {
	if r == nil || err == nil {
		return
	}
	traceID, spanID := extractTraceIDs(ctx)

	r.mu.Lock()
	r.extensionFailures++
	r.mu.Unlock()

	slog.ErrorContext(ctx, "DuckDB extension load failed.",
		"extension", extension,
		"error", err.Error(),
	)

	r.appendEvent(TelemetryEvent{
		ID:        r.nextID.Add(1),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Kind:      "extension_error",
		Severity:  "error",
		Summary:   "Failed to load DuckDB extension: " + extension,
		TraceID:   traceID,
		SpanID:    spanID,
		Attributes: map[string]string{
			"extension": extension,
			"error":     truncateSQL(err.Error(), 240),
		},
	})
}

func (r *Recorder) RecordKernelRestart(ctx context.Context, kernelKey string, reason string) {
	if r == nil {
		return
	}
	traceID, spanID := extractTraceIDs(ctx)

	r.mu.Lock()
	r.kernelRestarts++
	r.mu.Unlock()

	severity := "info"
	if reason != "manual" {
		severity = "warn"
		slog.WarnContext(ctx, "Python notebook kernel restarted.",
			"kernel_key", kernelKey,
			"reason", reason,
		)
	} else {
		slog.InfoContext(ctx, "Python notebook kernel restarted.",
			"kernel_key", kernelKey,
			"reason", reason,
		)
	}

	r.appendEvent(TelemetryEvent{
		ID:        r.nextID.Add(1),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Kind:      "kernel_restart",
		Severity:  severity,
		Summary:   "Python kernel restarted (" + reason + ")",
		TraceID:   traceID,
		SpanID:    spanID,
		Attributes: map[string]string{
			"kernel_key": kernelKey,
			"reason":     reason,
		},
	})
}

func (r *Recorder) RecordSourceWarning(ctx context.Context, sourceName, errMsg string) {
	if r == nil {
		return
	}
	traceID, spanID := extractTraceIDs(ctx)

	slog.WarnContext(ctx, "DuckDB source view setup skipped.",
		"source", sourceName,
		"error", errMsg,
	)

	r.appendEvent(TelemetryEvent{
		ID:        r.nextID.Add(1),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Kind:      "source_warning",
		Severity:  "warn",
		Summary:   "Skipped source \"" + sourceName + "\": " + truncateSQL(errMsg, 140),
		TraceID:   traceID,
		SpanID:    spanID,
		Attributes: map[string]string{
			"source": sourceName,
			"error":  truncateSQL(errMsg, 240),
		},
	})
}

func (r *Recorder) ClearEvents() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.events = r.events[:0]
	r.mu.Unlock()
}

func (r *Recorder) Snapshot(activeKernels int) TelemetrySnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var avgMs int64
	if r.totalQueries > 0 {
		avgMs = r.totalQueryMs / r.totalQueries
	}

	// Copy newest-first so the admin view shows latest events at the top.
	events := make([]TelemetryEvent, len(r.events))
	for i := range r.events {
		events[i] = r.events[len(r.events)-1-i]
	}

	serviceName := firstNonEmpty(os.Getenv("OTEL_SERVICE_NAME"), r.envCfg.ServiceName, r.envCfg.AppName, "DuckLens")
	otlpEndpoint := firstNonEmpty(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), r.envCfg.OTLPEndpoint)
	otlpTracesEndpoint := firstNonEmpty(os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"), r.envCfg.OTLPTracesEndpoint)
	sdkDisabled := r.envCfg.SDKDisabled
	if rawDisabled := strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED")); rawDisabled != "" {
		sdkDisabled = strings.EqualFold(rawDisabled, "true")
	}
	exporterActive := !sdkDisabled && (otlpEndpoint != "" || otlpTracesEndpoint != "")

	sampler := firstNonEmpty(os.Getenv("OTEL_TRACES_SAMPLER"), r.envCfg.Sampler, "parentbased_always_on")
	samplerArg := firstNonEmpty(os.Getenv("OTEL_TRACES_SAMPLER_ARG"), r.envCfg.SamplerArg)
	resourceAttrs := firstNonEmpty(os.Getenv("OTEL_RESOURCE_ATTRIBUTES"), r.envCfg.ResourceAttributes)
	logLevel := firstNonEmpty(os.Getenv("LOG_LEVEL"), r.envCfg.LogLevel, "info")
	logFormat := firstNonEmpty(os.Getenv("LOG_FORMAT"), r.envCfg.LogFormat, "text")
	logChannel := firstNonEmpty(os.Getenv("LOG_CHANNEL"), r.envCfg.LogChannel, "stderr")

	return TelemetrySnapshot{
		Config: OtelConfigSnapshot{
			ServiceName:          serviceName,
			OTLPEndpoint:         otlpEndpoint,
			OTLPTracesEndpoint:   otlpTracesEndpoint,
			SDKDisabled:          sdkDisabled,
			ExporterActive:       exporterActive,
			Sampler:              sampler,
			SamplerArg:           samplerArg,
			ResourceAttributes:   resourceAttrs,
			LogLevel:             logLevel,
			LogFormat:            logFormat,
			LogChannel:           logChannel,
			SlowQueryThresholdMs: r.slowQueryThresholdMs,
			AppEnv:               r.envCfg.AppEnv,
			GoVersion:            runtime.Version(),
			UptimeSeconds:        int64(time.Since(r.startedAt).Seconds()),
		},
		Stats: TelemetryStats{
			TotalQueries:      r.totalQueries,
			SlowQueries:       r.slowQueries,
			QueryErrors:       r.queryErrors,
			ExtensionFailures: r.extensionFailures,
			KernelRestarts:    r.kernelRestarts,
			AvgQueryMs:        avgMs,
			MaxQueryMs:        r.maxQueryMs,
			ActiveKernels:     activeKernels,
		},
		Events: events,
	}
}

func (r *Recorder) appendEvent(ev TelemetryEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.events) >= maxStoredEvents {
		copy(r.events, r.events[1:])
		r.events[len(r.events)-1] = ev
		return
	}
	r.events = append(r.events, ev)
}

func extractTraceIDs(ctx context.Context) (string, string) {
	if ctx == nil {
		return "", ""
	}
	sc := trace.SpanFromContext(ctx).SpanContext()
	if !sc.IsValid() {
		return "", ""
	}
	return sc.TraceID().String(), sc.SpanID().String()
}

func truncateSQL(s string, maxLen int) string {
	compact := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if len(compact) <= maxLen {
		return compact
	}
	return compact[:maxLen] + "…"
}

func intToString(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
