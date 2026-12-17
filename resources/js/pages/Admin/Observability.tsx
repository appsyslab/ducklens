import { Head, Link } from '@inertiajs/react';
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Clock,
  Cpu,
  Database,
  Radio,
  RefreshCw,
  Server,
  Terminal,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import EventsStreamCard from '../../features/observability/EventsStreamCard';
import PythonEnvCard from '../../features/observability/PythonEnvCard';
import { apiFetch } from '../../lib/csrf';
import type { ObservabilityPageProps, TelemetrySnapshot } from '../../types';

function formatUptime(sec: number): string {
  if (sec < 60) return `${sec}s`;
  const mins = Math.floor(sec / 60);
  if (mins < 60) return `${mins}m ${sec % 60}s`;
  const hrs = Math.floor(mins / 60);
  return `${hrs}h ${mins % 60}m`;
}

export default function Observability({
  snapshot: initialSnapshot,
  pythonEnv: initialPythonEnv,
}: ObservabilityPageProps) {
  const [snapshot, setSnapshot] = useState<TelemetrySnapshot>(initialSnapshot);
  const [refreshing, setRefreshing] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(false);

  async function refresh() {
    setRefreshing(true);
    try {
      const res = await apiFetch<TelemetrySnapshot>('/admin/observability/snapshot');
      if (res.ok && res.data?.config) {
        setSnapshot(res.data);
      }
    } finally {
      setRefreshing(false);
    }
  }

  async function clearEvents() {
    setRefreshing(true);
    try {
      const res = await apiFetch<TelemetrySnapshot>('/admin/observability/clear', {
        method: 'POST',
      });
      if (res.ok && res.data?.config) {
        setSnapshot(res.data);
      }
    } finally {
      setRefreshing(false);
    }
  }

  useEffect(() => {
    if (!autoRefresh) return;
    const id = window.setInterval(refresh, 5000);
    return () => window.clearInterval(id);
  }, [autoRefresh]);

  const { config, stats, events } = snapshot;

  return (
    <div className="min-h-screen cyber-bg text-slate-900 dark:text-slate-100">
      <Head title="Observability & OpenTelemetry" />

      {/* Top Navigation */}
      <header className="sticky top-0 z-30 border-b border-slate-200/80 dark:border-white/[0.08] glass-panel">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-4 sm:px-6">
          <div className="flex items-center gap-3">
            <Link
              href="/workbench"
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:border-cyan-400 transition"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Workbench
            </Link>
            <div className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-cyan-500 dark:text-cyan-400" />
              <h1 className="font-display text-sm sm:text-base font-bold text-slate-900 dark:text-white">
                OpenTelemetry &amp; Observability
              </h1>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <label className="hidden sm:inline-flex items-center gap-1.5 rounded-lg border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] px-2.5 py-1.5 text-xs text-slate-600 dark:text-slate-300 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => setAutoRefresh(e.target.checked)}
                className="rounded border-slate-400 text-cyan-500"
              />
              Live (5s)
            </label>
            <button
              type="button"
              onClick={refresh}
              disabled={refreshing}
              className="inline-flex items-center gap-1.5 rounded-lg neon-cyan-btn px-3 py-1.5 text-xs font-semibold text-slate-950 transition cursor-pointer disabled:opacity-60"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              Refresh
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 sm:px-6 py-8 space-y-6">
        {/* Exporter Status Banner */}
        <div className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-5 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div className="flex items-start gap-3">
            <div
              className={`mt-0.5 h-9 w-9 rounded-xl border flex items-center justify-center shrink-0 ${
                config.exporter_active
                  ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-500'
                  : 'border-amber-500/40 bg-amber-500/15 text-amber-500'
              }`}
            >
              <Radio className="h-4 w-4" />
            </div>
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="font-display text-base font-bold text-slate-900 dark:text-white">
                  OTLP Trace Exporter:{' '}
                  <span
                    className={
                      config.exporter_active
                        ? 'text-emerald-600 dark:text-emerald-400'
                        : 'text-amber-600 dark:text-amber-400'
                    }
                  >
                    {config.exporter_active
                      ? 'Active'
                      : config.sdk_disabled
                        ? 'Disabled'
                        : 'Not Configured'}
                  </span>
                </h2>
                <span className="rounded-full border border-slate-300 dark:border-white/10 px-2 py-0.5 font-mono text-[10px] text-slate-500 dark:text-slate-400">
                  {config.service_name} · {config.app_env}
                </span>
              </div>
              <p className="mt-1 text-xs text-slate-600 dark:text-slate-400">
                {config.exporter_active
                  ? `Exporting OpenTelemetry spans to ${config.otlp_traces_endpoint || config.otlp_endpoint + '/v1/traces'} (${config.sampler}).`
                  : 'Set OTEL_EXPORTER_OTLP_ENDPOINT (e.g. http://localhost:4318 for Jaeger, Grafana Tempo, or Sentry) to export distributed traces automatically.'}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-4 text-xs font-mono text-slate-500 dark:text-slate-400 shrink-0">
            <span>Uptime: {formatUptime(config.uptime_seconds)}</span>
            <span>{config.go_version}</span>
          </div>
        </div>

        {/* KPI Cards */}
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
          {[
            {
              label: 'DuckDB Queries',
              value: stats.total_queries,
              sub: `Avg ${stats.avg_query_ms}ms · Max ${stats.max_query_ms}ms`,
              icon: Database,
              accent: 'text-cyan-500',
            },
            {
              label: `Slow Queries (≥${config.slow_query_threshold_ms}ms)`,
              value: stats.slow_queries,
              sub: `${stats.query_errors} failed queries`,
              icon: Clock,
              accent: stats.slow_queries > 0 ? 'text-amber-500' : 'text-emerald-500',
            },
            {
              label: 'Extension Failures',
              value: stats.extension_failures,
              sub: 'httpfs / delta / unity_catalog',
              icon: AlertTriangle,
              accent: stats.extension_failures > 0 ? 'text-rose-500' : 'text-emerald-500',
            },
            {
              label: 'Python Kernel Restarts',
              value: stats.kernel_restarts,
              sub: `${stats.active_kernels} active kernel(s)`,
              icon: Cpu,
              accent: 'text-indigo-400',
            },
          ].map((kpi) => {
            const Icon = kpi.icon;
            return (
              <div
                key={kpi.label}
                className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-4"
              >
                <div className="flex items-center justify-between text-xs text-slate-500 dark:text-slate-400">
                  <span>{kpi.label}</span>
                  <Icon className={`h-4 w-4 ${kpi.accent}`} />
                </div>
                <div className="mt-2 font-display text-2xl font-bold text-slate-900 dark:text-white">
                  {kpi.value}
                </div>
                <div className="mt-1 font-mono text-[11px] text-slate-500 dark:text-slate-400">
                  {kpi.sub}
                </div>
              </div>
            );
          })}
        </div>

        {/* Framework OTel & Structured Logging Config */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div className="lg:col-span-7 rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-5">
            <div className="flex items-center gap-2 mb-4">
              <Server className="h-4 w-4 text-cyan-500" />
              <h3 className="font-display text-sm font-bold text-slate-900 dark:text-white">
                Laravel Go OpenTelemetry &amp; slog Configuration
              </h3>
            </div>
            <dl className="grid grid-cols-1 sm:grid-cols-2 gap-x-6 gap-y-3 text-xs">
              {[
                ['OTEL_SERVICE_NAME', config.service_name],
                ['OTEL_EXPORTER_OTLP_ENDPOINT', config.otlp_endpoint || '— (unset)'],
                [
                  'OTEL_EXPORTER_OTLP_TRACES_ENDPOINT',
                  config.otlp_traces_endpoint || '— (default /v1/traces)',
                ],
                [
                  'OTEL_TRACES_SAMPLER',
                  config.sampler_arg ? `${config.sampler} (${config.sampler_arg})` : config.sampler,
                ],
                ['LOG_LEVEL / FORMAT', `${config.log_level} · ${config.log_format}`],
                ['LOG_CHANNEL', config.log_channel],
                ['DUCKLENS_SLOW_QUERY_MS', `${config.slow_query_threshold_ms} ms`],
                ['OTEL_RESOURCE_ATTRIBUTES', config.resource_attributes || '— (none)'],
              ].map(([k, v]) => (
                <div key={k} className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
                  <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">{k}</dt>
                  <dd
                    className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate"
                    title={v}
                  >
                    {v}
                  </dd>
                </div>
              ))}
            </dl>
          </div>

          <div className="lg:col-span-5 rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-5 flex flex-col justify-between">
            <div>
              <div className="flex items-center gap-2 mb-3">
                <Terminal className="h-4 w-4 text-amber-400" />
                <h3 className="font-display text-sm font-bold text-slate-900 dark:text-white">
                  Quick OTLP Setup (Jaeger / Grafana / Sentry)
                </h3>
              </div>
              <p className="text-xs text-slate-600 dark:text-slate-400 leading-relaxed mb-3">
                Laravel Go automatically traces HTTP requests, SQLite/Postgres queries, and custom
                DuckDB &amp; Python kernel spans. Add these to <code className="font-mono">.env</code>:
              </p>
              <pre className="rounded-xl bg-slate-950 border border-white/10 p-3.5 font-mono text-[11px] text-cyan-200 overflow-auto leading-relaxed">
{`OTEL_SERVICE_NAME=ducklens
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
LOG_FORMAT=json
DUCKLENS_SLOW_QUERY_MS=250`}
              </pre>
            </div>
            <div className="mt-4 flex items-center gap-2 text-[11px] text-slate-500 dark:text-slate-400">
              <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400 shrink-0" />
              <span>JSON logs automatically include active trace_id, span_id, and request_id.</span>
            </div>
          </div>
        </div>

        <PythonEnvCard initialPythonEnv={initialPythonEnv} />

        <EventsStreamCard
          events={events}
          slowQueryThresholdMs={config.slow_query_threshold_ms}
          onClearEvents={() => void clearEvents()}
        />
      </main>
    </div>
  );
}
