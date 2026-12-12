import { useEffect, useMemo, useState } from 'react';
import { BarChart3, BookmarkPlus, LineChart, Trash2, TrendingUp } from 'lucide-react';
import { apiFetch } from '../lib/csrf';
import type { QueryParam, QueryResult, Visualization } from '../types';

interface ChartPoint {
  label: string;
  value: number;
}

interface ChartViewProps {
  workspaceId: number;
  sql: string;
  sqlParams?: QueryParam[];
  queryResult: QueryResult | null;
  savedVisualizations: Visualization[];
  activeSavedViz: Visualization | null;
  onSaved: (viz: Visualization) => void;
  onDeleted: (id: number) => void;
  onSelectSaved: (viz: Visualization) => void;
}

export default function ChartView({
  workspaceId,
  sql,
  sqlParams,
  queryResult,
  savedVisualizations,
  activeSavedViz,
  onSaved,
  onDeleted,
  onSelectSaved,
}: ChartViewProps) {
  const columns = queryResult?.columns ?? [];
  const [chartType, setChartType] = useState<'bar' | 'line' | 'area'>('bar');
  const [xCol, setXCol] = useState('');
  const [yCol, setYCol] = useState('');
  const [vizName, setVizName] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState<string | null>(null);

  useEffect(() => {
    if (activeSavedViz) {
      setChartType(activeSavedViz.chart_type);
      setXCol(activeSavedViz.x_column);
      setYCol(activeSavedViz.y_column);
      setVizName(activeSavedViz.name);
      return;
    }
    if (columns.length > 0) {
      if (!columns.some((c) => c.name === xCol)) {
        setXCol(columns[0].name);
      }
      if (!columns.some((c) => c.name === yCol)) {
        const numericCol = columns.find((c) =>
          /INT|DOUBLE|FLOAT|DECIMAL|HUGEINT|BIGINT|NUMERIC/i.test(c.type),
        );
        setYCol(numericCol?.name ?? columns[Math.min(1, columns.length - 1)].name);
      }
    }
  }, [columns, activeSavedViz]);

  const points: ChartPoint[] = useMemo(() => {
    if (activeSavedViz && !queryResult) {
      try {
        return JSON.parse(activeSavedViz.data_json) as ChartPoint[];
      } catch {
        return [];
      }
    }
    if (!queryResult || !xCol || !yCol) return [];
    const xIdx = queryResult.columns.findIndex((c) => c.name === xCol);
    const yIdx = queryResult.columns.findIndex((c) => c.name === yCol);
    if (xIdx < 0 || yIdx < 0) return [];

    return queryResult.rows.slice(0, 40).map((row, idx) => {
      const rawX = row[xIdx];
      const rawY = row[yIdx];
      const numY = typeof rawY === 'number' ? rawY : Number.parseFloat(String(rawY ?? '0'));
      return {
        label: rawX === null || rawX === undefined ? `Row ${idx + 1}` : String(rawX),
        value: Number.isFinite(numY) ? numY : 0,
      };
    });
  }, [queryResult, xCol, yCol, activeSavedViz]);

  async function saveVisualization() {
    if (!vizName.trim() || !xCol || !yCol || points.length === 0) return;
    setSaving(true);
    setSaveErr(null);

    const res = await apiFetch<Visualization & { message?: string }>(
      `/workspaces/${workspaceId}/visualizations`,
      {
        method: 'POST',
        body: JSON.stringify({
          name: vizName.trim(),
          chart_type: chartType,
          sql,
          params_json: JSON.stringify(sqlParams ?? []),
          x_column: xCol,
          y_column: yCol,
          data_json: JSON.stringify(points),
        }),
      },
    );

    setSaving(false);
    if (!res.ok) {
      setSaveErr(res.data.message ?? 'Could not save visualization.');
      return;
    }

    onSaved(res.data);
    setVizName('');
  }

  async function deleteViz(id: number) {
    const res = await apiFetch(`/visualizations/${id}`, { method: 'DELETE' });
    if (res.ok) onDeleted(id);
  }

  const maxVal = Math.max(...points.map((p) => p.value), 1);
  const minVal = Math.min(...points.map((p) => p.value), 0);
  const range = Math.max(maxVal - minVal, 1);

  const width = 760;
  const height = 240;
  const padL = 56;
  const padR = 20;
  const padT = 18;
  const padB = 46;
  const innerW = width - padL - padR;
  const innerH = height - padT - padB;

  const polylinePoints = points
    .map((p, i) => {
      const x = padL + (points.length === 1 ? innerW / 2 : (i / (points.length - 1)) * innerW);
      const y = padT + innerH - ((p.value - minVal) / range) * innerH;
      return `${x},${y}`;
    })
    .join(' ');

  return (
    <div className="flex h-full flex-col overflow-auto p-4 gap-4">
      {/* Builder Controls */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/70 dark:bg-black/25 px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-lg border border-slate-200 dark:border-white/10 p-0.5 bg-white dark:bg-black/40">
            {(['bar', 'line', 'area'] as const).map((t) => (
              <button
                key={t}
                type="button"
                onClick={() => setChartType(t)}
                className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 text-[11px] font-semibold capitalize cursor-pointer ${
                  chartType === t
                    ? 'bg-cyan-500 text-slate-950'
                    : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'
                }`}
              >
                {t === 'bar' && <BarChart3 className="h-3 w-3" />}
                {t === 'line' && <LineChart className="h-3 w-3" />}
                {t === 'area' && <TrendingUp className="h-3 w-3" />}
                {t}
              </button>
            ))}
          </div>

          {columns.length > 0 && (
            <>
              <select
                value={xCol}
                onChange={(e) => setXCol(e.target.value)}
                className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
              >
                {columns.map((c) => (
                  <option key={c.name} value={c.name}>
                    X: {c.name}
                  </option>
                ))}
              </select>

              <select
                value={yCol}
                onChange={(e) => setYCol(e.target.value)}
                className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
              >
                {columns.map((c) => (
                  <option key={c.name} value={c.name}>
                    Y: {c.name}
                  </option>
                ))}
              </select>
            </>
          )}
        </div>

        <div className="flex items-center gap-2">
          <input
            type="text"
            value={vizName}
            onChange={(e) => setVizName(e.target.value)}
            placeholder="Visualization name..."
            className="w-44 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 text-xs focus:outline-none focus:border-cyan-400"
          />
          <button
            type="button"
            onClick={() => void saveVisualization()}
            disabled={saving || !vizName.trim() || points.length === 0}
            className="inline-flex items-center gap-1.5 rounded-lg neon-amber-btn disabled:opacity-40 px-3 py-1 text-xs font-semibold text-slate-950 cursor-pointer"
          >
            <BookmarkPlus className="h-3.5 w-3.5" />
            {saving ? 'Saving...' : 'Save to Workspace'}
          </button>
        </div>
      </div>

      {saveErr && (
        <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-400">
          {saveErr}
        </div>
      )}

      {/* Chart Canvas */}
      {points.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-slate-300 dark:border-white/15 p-8 text-center">
          <BarChart3 className="h-7 w-7 text-cyan-400/70 mb-2" />
          <p className="font-display text-sm font-semibold text-slate-700 dark:text-slate-200">
            Run a SQL query to visualize results
          </p>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
            Pick any X and Y column to render a chart and save it to your active workspace.
          </p>
        </div>
      ) : (
        <div className="rounded-2xl border border-slate-200 dark:border-white/10 bg-white/70 dark:bg-black/30 p-4">
          <svg viewBox={`0 0 ${width} ${height}`} className="w-full h-60 overflow-visible">
            <defs>
              <linearGradient id="neonBarGrad" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.95" />
                <stop offset="100%" stopColor="#6366f1" stopOpacity="0.45" />
              </linearGradient>
              <linearGradient id="neonAreaGrad" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.4" />
                <stop offset="100%" stopColor="#22d3ee" stopOpacity="0.02" />
              </linearGradient>
            </defs>

            {/* Horizontal Gridlines */}
            {[0, 0.25, 0.5, 0.75, 1].map((frac) => {
              const y = padT + innerH - frac * innerH;
              const tickVal = minVal + frac * range;
              return (
                <g key={frac}>
                  <line
                    x1={padL}
                    x2={width - padR}
                    y1={y}
                    y2={y}
                    stroke="currentColor"
                    strokeOpacity="0.1"
                    strokeDasharray="3 3"
                  />
                  <text
                    x={padL - 8}
                    y={y + 3}
                    textAnchor="end"
                    className="fill-slate-400 font-mono text-[9px]"
                  >
                    {tickVal >= 1000 ? `${(tickVal / 1000).toFixed(1)}k` : tickVal.toFixed(0)}
                  </text>
                </g>
              );
            })}

            {chartType === 'bar' &&
              points.map((p, i) => {
                const slot = innerW / points.length;
                const barW = Math.max(8, Math.min(44, slot * 0.65));
                const x = padL + i * slot + (slot - barW) / 2;
                const h = Math.max(2, ((p.value - minVal) / range) * innerH);
                const y = padT + innerH - h;
                return (
                  <g key={i}>
                    <rect
                      x={x}
                      y={y}
                      width={barW}
                      height={h}
                      rx={4}
                      fill="url(#neonBarGrad)"
                    >
                      <title>{`${p.label}: ${p.value}`}</title>
                    </rect>
                    {points.length <= 16 && (
                      <text
                        x={x + barW / 2}
                        y={height - 14}
                        textAnchor="middle"
                        className="fill-slate-400 font-mono text-[9px]"
                      >
                        {p.label.slice(0, 11)}
                      </text>
                    )}
                  </g>
                );
              })}

            {chartType === 'area' && points.length > 1 && (
              <polygon
                points={`${padL},${padT + innerH} ${polylinePoints} ${width - padR},${padT + innerH}`}
                fill="url(#neonAreaGrad)"
              />
            )}

            {(chartType === 'line' || chartType === 'area') && (
              <>
                <polyline
                  fill="none"
                  stroke="#22d3ee"
                  strokeWidth="2.5"
                  strokeLinejoin="round"
                  points={polylinePoints}
                />
                {points.map((p, i) => {
                  const x =
                    padL + (points.length === 1 ? innerW / 2 : (i / (points.length - 1)) * innerW);
                  const y = padT + innerH - ((p.value - minVal) / range) * innerH;
                  return (
                    <g key={i}>
                      <circle cx={x} cy={y} r={3.5} fill="#fbbf24" stroke="#050811" strokeWidth="1.5">
                        <title>{`${p.label}: ${p.value}`}</title>
                      </circle>
                      {points.length <= 14 && (
                        <text
                          x={x}
                          y={height - 14}
                          textAnchor="middle"
                          className="fill-slate-400 font-mono text-[9px]"
                        >
                          {p.label.slice(0, 10)}
                        </text>
                      )}
                    </g>
                  );
                })}
              </>
            )}
          </svg>
        </div>
      )}

      {/* Workspace Saved Visualizations */}
      {savedVisualizations.length > 0 && (
        <div className="space-y-2">
          <p className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-cyan-400/80">
            Saved Workspace Visualizations ({savedVisualizations.length})
          </p>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2.5">
            {savedVisualizations.map((v) => (
              <div
                key={v.id}
                className={`group flex items-center justify-between rounded-xl border px-3 py-2.5 transition ${
                  activeSavedViz?.id === v.id
                    ? 'border-cyan-400 bg-cyan-500/10'
                    : 'border-slate-200 dark:border-white/10 bg-white/60 dark:bg-black/25 hover:border-cyan-400/50'
                }`}
              >
                <button
                  type="button"
                  onClick={() => onSelectSaved(v)}
                  className="min-w-0 flex-1 text-left cursor-pointer"
                >
                  <p className="truncate font-display text-xs font-semibold text-slate-900 dark:text-white">
                    {v.name}
                  </p>
                  <p className="mt-0.5 font-mono text-[10px] text-slate-400">
                    {v.chart_type.toUpperCase()} · {v.x_column} vs {v.y_column}
                  </p>
                </button>
                <button
                  type="button"
                  onClick={() => void deleteViz(v.id)}
                  className="rounded p-1 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
