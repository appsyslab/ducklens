import {
  BookOpen,
  Bookmark,
  Database,
  LayoutDashboard,
  LineChart,
  Loader2,
  RefreshCw,
} from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { apiFetch } from '../lib/csrf';
import { parseSqlParams, parseStoredParams } from '../lib/sqlParams';
import type { QueryParam, Visualization, Workspace } from '../types';
import SqlParamsBar from './SqlParamsBar';

interface ChartPoint {
  label: string;
  value: number;
}

interface DashboardViewProps {
  workspace: Workspace;
  counts: {
    sources: number;
    savedQueries: number;
    visualizations: number;
    notebooks: number;
  };
  visualizations: Visualization[];
  onRefreshed: (updated: Visualization[]) => void;
  onOpenVisualization: (viz: Visualization) => void;
}

function MiniChart({ viz }: { viz: Visualization }) {
  let points: ChartPoint[] = [];
  try {
    points = JSON.parse(viz.data_json) as ChartPoint[];
  } catch {
    points = [];
  }

  if (points.length === 0) {
    return (
      <div className="flex h-40 items-center justify-center text-xs text-slate-400">
        No data points — click Refresh All Live.
      </div>
    );
  }

  const maxVal = Math.max(...points.map((p) => p.value), 1);
  const minVal = Math.min(...points.map((p) => p.value), 0);
  const range = Math.max(maxVal - minVal, 1);

  const width = 420;
  const height = 160;
  const padL = 42;
  const padR = 12;
  const padT = 12;
  const padB = 28;
  const innerW = width - padL - padR;
  const innerH = height - padT - padB;

  const poly = points
    .map((p, i) => {
      const x = padL + (points.length === 1 ? innerW / 2 : (i / (points.length - 1)) * innerW);
      const y = padT + innerH - ((p.value - minVal) / range) * innerH;
      return `${x},${y}`;
    })
    .join(' ');

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-40">
      <defs>
        <linearGradient id={`dashBar-${viz.id}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.95" />
          <stop offset="100%" stopColor="#6366f1" stopOpacity="0.45" />
        </linearGradient>
        <linearGradient id={`dashArea-${viz.id}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.35" />
          <stop offset="100%" stopColor="#22d3ee" stopOpacity="0.02" />
        </linearGradient>
      </defs>

      {[0, 0.5, 1].map((f) => {
        const y = padT + innerH - f * innerH;
        const tv = minVal + f * range;
        return (
          <g key={f}>
            <line x1={padL} x2={width - padR} y1={y} y2={y} stroke="currentColor" strokeOpacity="0.08" />
            <text x={padL - 6} y={y + 3} textAnchor="end" className="fill-slate-400 font-mono text-[8px]">
              {tv >= 1000 ? `${(tv / 1000).toFixed(1)}k` : tv.toFixed(0)}
            </text>
          </g>
        );
      })}

      {viz.chart_type === 'bar' &&
        points.map((p, i) => {
          const slot = innerW / points.length;
          const bw = Math.max(6, Math.min(30, slot * 0.65));
          const x = padL + i * slot + (slot - bw) / 2;
          const h = Math.max(2, ((p.value - minVal) / range) * innerH);
          const y = padT + innerH - h;
          return (
            <g key={i}>
              <rect x={x} y={y} width={bw} height={h} rx={3} fill={`url(#dashBar-${viz.id})`}>
                <title>{`${p.label}: ${p.value}`}</title>
              </rect>
              {points.length <= 10 && (
                <text x={x + bw / 2} y={height - 8} textAnchor="middle" className="fill-slate-400 font-mono text-[8px]">
                  {p.label.slice(0, 8)}
                </text>
              )}
            </g>
          );
        })}

      {viz.chart_type === 'area' && points.length > 1 && (
        <polygon
          points={`${padL},${padT + innerH} ${poly} ${width - padR},${padT + innerH}`}
          fill={`url(#dashArea-${viz.id})`}
        />
      )}

      {(viz.chart_type === 'line' || viz.chart_type === 'area') && (
        <>
          <polyline fill="none" stroke="#22d3ee" strokeWidth="2" points={poly} />
          {points.map((p, i) => {
            const x = padL + (points.length === 1 ? innerW / 2 : (i / (points.length - 1)) * innerW);
            const y = padT + innerH - ((p.value - minVal) / range) * innerH;
            return (
              <circle key={i} cx={x} cy={y} r={3} fill="#fbbf24">
                <title>{`${p.label}: ${p.value}`}</title>
              </circle>
            );
          })}
        </>
      )}
    </svg>
  );
}

export default function DashboardView({
  workspace,
  counts,
  visualizations,
  onRefreshed,
  onOpenVisualization,
}: DashboardViewProps) {
  const [refreshing, setRefreshing] = useState(false);
  const [lastRefreshed, setLastRefreshed] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<number, string>>({});
  const [dashboardParams, setDashboardParams] = useState<QueryParam[]>([]);

  const aggregatedSql = useMemo(
    () => visualizations.map((v) => v.sql || '').join('\n'),
    [visualizations],
  );

  useEffect(() => {
    const byName = new Map<string, QueryParam>();
    for (const viz of visualizations) {
      const saved = parseStoredParams(viz.params_json);
      for (const p of saved) {
        if (!byName.has(p.name)) {
          byName.set(p.name, { ...p });
        }
      }
      const parsed = parseSqlParams(viz.sql || '');
      for (const ph of parsed) {
        if (!byName.has(ph.name)) {
          byName.set(ph.name, {
            name: ph.name,
            type: ph.type,
            value: '',
            default: ph.hasDefault ? ph.defaultValue : undefined,
          });
        }
      }
    }

    setDashboardParams((prev) => {
      const prevMap = new Map(prev.map((p) => [p.name, p]));
      return Array.from(byName.values()).map((base) => {
        const existing = prevMap.get(base.name);
        return existing ? { ...base, value: existing.value, type: existing.type } : base;
      });
    });
  }, [visualizations]);

  async function refreshAll() {
    setRefreshing(true);
    setErrors({});
    const res = await apiFetch<{
      visualizations?: Visualization[];
      errors?: Record<number, string>;
    }>(`/workspaces/${workspace.id}/dashboard/refresh`, {
      method: 'POST',
      body: JSON.stringify({ params: dashboardParams }),
    });
    setRefreshing(false);

    if (res.ok && res.data.visualizations) {
      onRefreshed(res.data.visualizations);
      setErrors(res.data.errors ?? {});
      setLastRefreshed(new Date().toLocaleTimeString());
    }
  }

  return (
    <div className="flex h-full flex-col overflow-auto p-4 gap-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <div className="h-8 w-8 rounded-xl bg-gradient-to-br from-cyan-400 to-indigo-500 flex items-center justify-center text-slate-950 shadow-lg shadow-cyan-500/20">
            <LayoutDashboard className="h-4 w-4" />
          </div>
          <div>
            <h2 className="font-display text-sm font-bold text-slate-900 dark:text-white">
              {workspace.name} — Live Dashboard
            </h2>
            <p className="font-mono text-[10px] text-slate-500 dark:text-slate-400">
              {lastRefreshed
                ? `Last live refresh at ${lastRefreshed}`
                : 'Re-execute all workspace charts against live Local, S3, and Unity Catalog data'}
            </p>
          </div>
        </div>

        <button
          type="button"
          onClick={() => void refreshAll()}
          disabled={refreshing || visualizations.length === 0}
          className="inline-flex items-center gap-1.5 rounded-xl neon-cyan-btn disabled:opacity-40 px-3.5 py-1.5 text-xs font-semibold text-slate-950 cursor-pointer"
        >
          {refreshing ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          ) : (
            <RefreshCw className="h-3.5 w-3.5" />
          )}
          {refreshing ? 'Refreshing Live...' : 'Refresh All Live'}
        </button>
      </div>

      {/* Dashboard Parameters (when any visualization uses {{param}}) */}
      {dashboardParams.length > 0 && (
        <div className="rounded-xl border border-indigo-500/25 overflow-hidden">
          <SqlParamsBar
            sql={aggregatedSql}
            params={dashboardParams}
            onChange={setDashboardParams}
            title="Dashboard Parameters"
            showPreviewToggle={false}
          />
        </div>
      )}

      {/* KPI Telemetry Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        {[
          { label: 'Datasets', value: counts.sources, icon: Database, color: 'text-cyan-400' },
          { label: 'Saved Queries', value: counts.savedQueries, icon: Bookmark, color: 'text-indigo-400' },
          { label: 'Visualizations', value: counts.visualizations, icon: LineChart, color: 'text-amber-400' },
          { label: 'Notebooks', value: counts.notebooks, icon: BookOpen, color: 'text-emerald-400' },
        ].map((kpi) => {
          const Icon = kpi.icon;
          return (
            <div
              key={kpi.label}
              className="rounded-xl border border-slate-200 dark:border-white/10 bg-white/70 dark:bg-black/25 px-3.5 py-3 flex items-center justify-between"
            >
              <div>
                <p className="font-mono text-[10px] uppercase tracking-wider text-slate-400">
                  {kpi.label}
                </p>
                <p className="mt-0.5 font-display text-xl font-bold text-slate-900 dark:text-white tabular-nums">
                  {kpi.value}
                </p>
              </div>
              <Icon className={`h-5 w-5 ${kpi.color}`} />
            </div>
          );
        })}
      </div>

      {/* Live Charts Grid */}
      {visualizations.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-slate-300 dark:border-white/15 p-10 text-center">
          <LayoutDashboard className="h-8 w-8 text-cyan-400/70 mb-2" />
          <p className="font-display text-sm font-semibold text-slate-700 dark:text-slate-200">
            No pinned visualizations in this workspace yet
          </p>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400 max-w-sm">
            Run a SQL query, open the Visualizations tab, and click &ldquo;Save to Workspace&rdquo; to pin live charts here.
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {visualizations.map((viz) => (
            <div
              key={viz.id}
              onClick={() => onOpenVisualization(viz)}
              className="rounded-2xl border border-slate-200 dark:border-white/10 bg-white/75 dark:bg-black/30 p-4 hover:border-cyan-400/50 transition cursor-pointer shadow-sm"
            >
              <div className="flex items-center justify-between mb-2">
                <div>
                  <h3 className="font-display text-xs font-bold text-slate-900 dark:text-white">
                    {viz.name}
                  </h3>
                  <p className="font-mono text-[10px] text-slate-400">
                    {viz.chart_type.toUpperCase()} · {viz.x_column} vs {viz.y_column}
                  </p>
                </div>
                <span className="rounded-md bg-cyan-500/10 border border-cyan-500/20 px-2 py-0.5 font-mono text-[10px] text-cyan-600 dark:text-cyan-300">
                  Live SQL
                </span>
              </div>

              {errors[viz.id] && (
                <p className="mb-2 rounded bg-rose-500/10 px-2 py-1 font-mono text-[10px] text-rose-400">
                  {errors[viz.id]}
                </p>
              )}

              <MiniChart viz={viz} />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
