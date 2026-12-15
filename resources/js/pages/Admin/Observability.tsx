import { Head, Link } from '@inertiajs/react';
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Clock,
  Cpu,
  Database,
  Download,
  Package,
  Radio,
  RefreshCw,
  Server,
  Terminal,
  Trash2,
  XCircle,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type { ObservabilityPageProps, PythonEnvStatus, TelemetrySnapshot } from '../../types';

const KIND_LABELS: Record<string, { label: string; badge: string }> = {
  slow_query: {
    label: 'Slow Query',
    badge: 'border-amber-500/40 bg-amber-500/15 text-amber-700 dark:text-amber-300',
  },
  query_error: {
    label: 'Query Error',
    badge: 'border-rose-500/40 bg-rose-500/15 text-rose-700 dark:text-rose-300',
  },
  extension_error: {
    label: 'Extension Error',
    badge: 'border-orange-500/40 bg-orange-500/15 text-orange-700 dark:text-orange-300',
  },
  kernel_restart: {
    label: 'Kernel Restart',
    badge: 'border-cyan-500/40 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300',
  },
  source_warning: {
    label: 'Source Warning',
    badge: 'border-amber-500/40 bg-amber-500/15 text-amber-700 dark:text-amber-300',
  },
};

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
  const [pythonEnv, setPythonEnv] = useState<PythonEnvStatus>(initialPythonEnv);
  const [pkgInput, setPkgInput] = useState('');
  const [installingPkgs, setInstallingPkgs] = useState(false);
  const [pipOutput, setPipOutput] = useState<string | null>(null);
  const [pipError, setPipError] = useState<string | null>(null);
  const [filter, setFilter] = useState<string>('all');
  const [refreshing, setRefreshing] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(false);

  async function installPackages(pkgs: string[]) {
    if (pkgs.length === 0) return;
    setInstallingPkgs(true);
    setPipError(null);
    setPipOutput(null);
    try {
      const res = await apiFetch<{
        installed?: boolean;
        output?: string;
        error?: string;
        python_env?: PythonEnvStatus;
      }>('/admin/python/install', {
        method: 'POST',
        body: JSON.stringify({ packages: pkgs }),
      });
      if (!res.ok) {
        setPipError(res.data?.error ?? 'Failed to install packages.');
        if (res.data?.output) setPipOutput(res.data.output);
        return;
      }
      if (res.data?.output) setPipOutput(res.data.output);
      if (res.data?.python_env) setPythonEnv(res.data.python_env);
      setPkgInput('');
    } finally {
      setInstallingPkgs(false);
    }
  }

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
  const visibleEvents =
    filter === 'all' ? events : events.filter((ev) => ev.kind === filter);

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
                    {config.exporter_active ? 'Active' : config.sdk_disabled ? 'Disabled' : 'Not Configured'}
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
                ['OTEL_EXPORTER_OTLP_TRACES_ENDPOINT', config.otlp_traces_endpoint || '— (default /v1/traces)'],
                ['OTEL_TRACES_SAMPLER', config.sampler_arg ? `${config.sampler} (${config.sampler_arg})` : config.sampler],
                ['LOG_LEVEL / FORMAT', `${config.log_level} · ${config.log_format}`],
                ['LOG_CHANNEL', config.log_channel],
                ['DUCKLENS_SLOW_QUERY_MS', `${config.slow_query_threshold_ms} ms`],
                ['OTEL_RESOURCE_ATTRIBUTES', config.resource_attributes || '— (none)'],
              ].map(([k, v]) => (
                <div key={k} className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
                  <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">{k}</dt>
                  <dd className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate" title={v}>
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

        {/* Python Venv & Nexus / PyPI Packages */}
        <div className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <Package className="h-4 w-4 text-cyan-500" />
              <h3 className="font-display text-sm font-bold text-slate-900 dark:text-white">
                Python Notebook Environment &amp; Packages (PyPI / Nexus)
              </h3>
            </div>
            {pythonEnv.default_packages.length > 0 && (
              <button
                type="button"
                disabled={installingPkgs || !pythonEnv.enabled}
                onClick={() => installPackages(pythonEnv.default_packages)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-500/40 bg-cyan-500/10 hover:bg-cyan-500/20 px-3 py-1.5 text-xs font-semibold text-cyan-700 dark:text-cyan-300 transition cursor-pointer disabled:opacity-50"
              >
                <Download className="h-3.5 w-3.5" />
                Install Default Set ({pythonEnv.default_packages.join(', ')})
              </button>
            )}
          </div>

          <dl className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
            <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
              <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">PYTHON BINARY</dt>
              <dd className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate" title={pythonEnv.python_bin}>
                {pythonEnv.python_bin || 'Not found'}
              </dd>
            </div>
            <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
              <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">PIP INDEX / NEXUS URL</dt>
              <dd className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate" title={pythonEnv.index_url || 'Default PyPI'}>
                {pythonEnv.index_url || 'Default PyPI (pypi.org)'}
              </dd>
            </div>
            <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
              <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">TRUSTED HOSTS / CERT</dt>
              <dd className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate">
                {pythonEnv.trusted_hosts.length > 0
                  ? pythonEnv.trusted_hosts.join(', ')
                  : pythonEnv.cert_path || 'System CA'}
              </dd>
            </div>
            <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
              <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">ALLOWED PACKAGES POLICY</dt>
              <dd className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate" title={pythonEnv.allowed_packages.join(', ') || 'Unrestricted'}>
                {pythonEnv.allowed_packages.length > 0
                  ? pythonEnv.allowed_packages.join(', ')
                  : 'Unrestricted (all PyPI specs)'}
              </dd>
            </div>
          </dl>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              const pkgs = pkgInput
                .replace(/,/g, ' ')
                .split(/\s+/)
                .map((s) => s.trim())
                .filter(Boolean);
              void installPackages(pkgs);
            }}
            className="flex flex-col sm:flex-row gap-2"
          >
            <input
              type="text"
              value={pkgInput}
              onChange={(e) => setPkgInput(e.target.value)}
              disabled={installingPkgs || !pythonEnv.enabled}
              placeholder="e.g. requests pandas>=2.0 duckdb"
              className="flex-1 rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3.5 py-2 font-mono text-xs text-slate-900 dark:text-white placeholder:text-slate-400 focus:outline-none focus:border-cyan-400"
            />
            <button
              type="submit"
              disabled={installingPkgs || !pythonEnv.enabled || pkgInput.trim() === ''}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl neon-cyan-btn px-4 py-2 text-xs font-semibold text-slate-950 transition cursor-pointer disabled:opacity-50"
            >
              <Download className="h-3.5 w-3.5" />
              {installingPkgs ? 'Installing...' : 'Install into Venv'}
            </button>
          </form>

          {pipError && (
            <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-700 dark:text-rose-300 font-mono">
              {pipError}
            </div>
          )}

          {pipOutput && (
            <pre className="max-h-40 overflow-auto rounded-xl border border-white/10 bg-slate-950 p-3 font-mono text-[11px] text-slate-200">
              {pipOutput}
            </pre>
          )}

          <div>
            <p className="font-mono text-[10px] uppercase tracking-wider text-slate-500 dark:text-slate-400 mb-2">
              Installed Packages ({pythonEnv.installed.length})
            </p>
            <div className="flex flex-wrap gap-1.5 max-h-28 overflow-auto">
              {pythonEnv.installed.map((p) => (
                <span
                  key={p.name}
                  className="rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] px-2 py-0.5 font-mono text-[11px] text-slate-700 dark:text-slate-300"
                >
                  {p.name}
                  <span className="text-slate-400">=={p.version}</span>
                </span>
              ))}
            </div>
          </div>
        </div>

        {/* Structured Events Stream */}
        <div className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200/80 dark:border-white/[0.08] px-5 py-3.5">
            <div className="flex items-center gap-2">
              <h3 className="font-display text-sm font-bold text-slate-900 dark:text-white">
                Structured Observability Events ({visibleEvents.length})
              </h3>
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              {[
                { key: 'all', label: 'All' },
                { key: 'slow_query', label: 'Slow Queries' },
                { key: 'query_error', label: 'Query Errors' },
                { key: 'extension_error', label: 'Extension Errors' },
                { key: 'source_warning', label: 'Source Warnings' },
                { key: 'kernel_restart', label: 'Kernel Restarts' },
              ].map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  onClick={() => setFilter(tab.key)}
                  className={`rounded-lg px-2.5 py-1 text-[11px] font-semibold transition cursor-pointer ${
                    filter === tab.key
                      ? 'bg-cyan-500 text-slate-950'
                      : 'border border-slate-200 dark:border-white/10 text-slate-600 dark:text-slate-300 hover:border-cyan-400'
                  }`}
                >
                  {tab.label}
                </button>
              ))}
              {events.length > 0 && (
                <button
                  type="button"
                  onClick={clearEvents}
                  className="ml-1 inline-flex items-center gap-1 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-1 text-[11px] font-semibold text-rose-600 dark:text-rose-300 hover:bg-rose-500/20 cursor-pointer"
                >
                  <Trash2 className="h-3 w-3" />
                  Clear
                </button>
              )}
            </div>
          </div>

          {visibleEvents.length === 0 ? (
            <div className="px-6 py-12 text-center text-xs text-slate-500 dark:text-slate-400">
              <CheckCircle2 className="h-7 w-7 text-emerald-400 mx-auto mb-2" />
              <p className="font-semibold text-slate-700 dark:text-slate-200">
                No anomalies recorded yet.
              </p>
              <p className="mt-1">
                Slow DuckDB queries (≥{config.slow_query_threshold_ms}ms), query errors, S3/UC
                extension failures, and Python kernel restarts will appear here with trace IDs.
              </p>
            </div>
          ) : (
            <div className="divide-y divide-slate-200/70 dark:divide-white/[0.06]">
              {visibleEvents.map((ev) => {
                const meta = KIND_LABELS[ev.kind] ?? {
                  label: ev.kind,
                  badge: 'border-slate-400/40 bg-slate-500/10 text-slate-400',
                };
                return (
                  <div key={ev.id} className="px-5 py-3.5 text-xs space-y-1.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        {ev.severity === 'error' ? (
                          <XCircle className="h-3.5 w-3.5 text-rose-400 shrink-0" />
                        ) : (
                          <AlertTriangle className="h-3.5 w-3.5 text-amber-400 shrink-0" />
                        )}
                        <span className={`rounded-md border px-2 py-0.5 font-mono text-[10px] font-semibold ${meta.badge}`}>
                          {meta.label}
                        </span>
                        {ev.duration_ms > 0 && (
                          <span className="font-mono text-[11px] text-amber-600 dark:text-amber-300">
                            {ev.duration_ms}ms
                          </span>
                        )}
                      </div>
                      <span className="font-mono text-[10px] text-slate-400">
                        {new Date(ev.timestamp).toLocaleString()}
                      </span>
                    </div>

                    <p className="font-mono text-[11px] text-slate-800 dark:text-slate-200 break-all">
                      {ev.summary}
                    </p>

                    <div className="flex flex-wrap items-center gap-3 font-mono text-[10px] text-slate-500 dark:text-slate-400">
                      {ev.trace_id && <span>trace_id={ev.trace_id}</span>}
                      {ev.span_id && <span>span_id={ev.span_id}</span>}
                      {Object.entries(ev.attributes ?? {}).map(([ak, av]) => (
                        <span key={ak}>
                          {ak}={av}
                        </span>
                      ))}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </main>
    </div>
  );
}
