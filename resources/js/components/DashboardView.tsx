import {
  BookOpen,
  Bookmark,
  Database,
  Download,
  Filter,
  GripVertical,
  Image as ImageIcon,
  LayoutDashboard,
  LineChart,
  Loader2,
  Maximize2,
  Minimize2,
  RefreshCw,
  X,
} from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { exportSvgElementAsPng, exportSvgElementAsSvg } from '../lib/chartExport';
import { apiFetch } from '../lib/csrf';
import { parseSqlParams, parseStoredParams } from '../lib/sqlParams';
import type { QueryParam, Visualization, Workspace } from '../types';
import ChartRenderer, { parseChartData } from './ChartRenderer';
import SqlParamsBar from './SqlParamsBar';

interface CrossFilter {
  column: string;
  value: string;
}

interface VizLayout {
  order: number;
  col_span: number;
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

function parseVizLayout(raw: string | undefined, fallbackOrder: number): VizLayout {
  if (!raw || !raw.trim()) {
    return { order: fallbackOrder, col_span: 1 };
  }
  try {
    const parsed = JSON.parse(raw) as { order?: number; col_span?: number };
    return {
      order: typeof parsed.order === 'number' ? parsed.order : fallbackOrder,
      col_span: parsed.col_span === 2 ? 2 : 1,
    };
  } catch {
    return { order: fallbackOrder, col_span: 1 };
  }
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
  const [crossFilters, setCrossFilters] = useState<CrossFilter[]>([]);
  const [draggedId, setDraggedId] = useState<number | null>(null);
  const [dragOverId, setDragOverId] = useState<number | null>(null);
  const [savingLayout, setSavingLayout] = useState(false);

  const svgRefs = useRef<Record<number, SVGSVGElement | null>>({});

  const orderedVisualizations = useMemo(() => {
    return visualizations
      .map((viz, idx) => ({
        viz,
        layout: parseVizLayout(viz.layout_json, idx),
        idx,
      }))
      .sort((a, b) => a.layout.order - b.layout.order || a.idx - b.idx);
  }, [visualizations]);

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

  async function refreshAll(overrideFilters?: CrossFilter[]) {
    const filtersToSend = overrideFilters ?? crossFilters;
    setRefreshing(true);
    setErrors({});
    const res = await apiFetch<{
      visualizations?: Visualization[];
      errors?: Record<number, string>;
    }>(`/workspaces/${workspace.id}/dashboard/refresh`, {
      method: 'POST',
      body: JSON.stringify({
        params: dashboardParams,
        cross_filters: filtersToSend,
      }),
    });
    setRefreshing(false);

    if (res.ok && res.data.visualizations) {
      onRefreshed(res.data.visualizations);
      setErrors(res.data.errors ?? {});
      setLastRefreshed(new Date().toLocaleTimeString());
    }
  }

  async function persistLayout(nextItems: { id: number; order: number; col_span: number }[]) {
    setSavingLayout(true);
    const res = await apiFetch<{ visualizations?: Visualization[] }>(
      `/workspaces/${workspace.id}/dashboard/layout`,
      {
        method: 'PUT',
        body: JSON.stringify({ items: nextItems }),
      },
    );
    setSavingLayout(false);
    if (res.ok && res.data.visualizations) {
      onRefreshed(res.data.visualizations);
    }
  }

  function handleDropOnCard(targetId: number) {
    if (draggedId === null || draggedId === targetId) {
      setDraggedId(null);
      setDragOverId(null);
      return;
    }

    const list = orderedVisualizations.map((entry) => ({
      id: entry.viz.id,
      col_span: entry.layout.col_span,
    }));
    const fromIdx = list.findIndex((i) => i.id === draggedId);
    const toIdx = list.findIndex((i) => i.id === targetId);
    if (fromIdx < 0 || toIdx < 0) {
      setDraggedId(null);
      setDragOverId(null);
      return;
    }

    const [moved] = list.splice(fromIdx, 1);
    list.splice(toIdx, 0, moved);

    const payload = list.map((item, idx) => ({
      id: item.id,
      order: idx,
      col_span: item.col_span,
    }));

    setDraggedId(null);
    setDragOverId(null);
    void persistLayout(payload);
  }

  function toggleColSpan(vizId: number) {
    const payload = orderedVisualizations.map((entry, idx) => ({
      id: entry.viz.id,
      order: idx,
      col_span: entry.viz.id === vizId ? (entry.layout.col_span === 2 ? 1 : 2) : entry.layout.col_span,
    }));
    void persistLayout(payload);
  }

  function toggleCrossFilter(column: string, value: string) {
    const col = column.trim();
    if (!col) return;
    const exists = crossFilters.some((f) => f.column === col && f.value === value);
    const next = exists
      ? crossFilters.filter((f) => !(f.column === col && f.value === value))
      : [...crossFilters.filter((f) => f.column !== col), { column: col, value }];
    setCrossFilters(next);
    void refreshAll(next);
  }

  function removeCrossFilter(column: string) {
    const next = crossFilters.filter((f) => f.column !== column);
    setCrossFilters(next);
    void refreshAll(next);
  }

  function clearCrossFilters() {
    setCrossFilters([]);
    void refreshAll([]);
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
              {savingLayout
                ? 'Saving layout...'
                : lastRefreshed
                  ? `Last live refresh at ${lastRefreshed} · Drag cards to reorder or click chart points to cross-filter`
                  : 'Drag cards to reorder, resize width, export SVG/PNG, or click chart points to cross-filter'}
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

      {/* Active Ephemeral Cross-Filters */}
      {crossFilters.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 rounded-xl border border-amber-500/35 bg-amber-500/10 px-3 py-2 text-xs">
          <span className="inline-flex items-center gap-1 font-mono text-[10px] font-semibold uppercase tracking-wider text-amber-700 dark:text-amber-300">
            <Filter className="h-3 w-3" />
            Cross-Filters (ephemeral):
          </span>
          {crossFilters.map((cf) => (
            <span
              key={`${cf.column}=${cf.value}`}
              className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-white/80 dark:bg-black/40 px-2 py-0.5 font-mono text-[11px] text-slate-800 dark:text-amber-200"
            >
              <span>
                {cf.column} = <strong>{cf.value}</strong>
              </span>
              <button
                type="button"
                onClick={() => removeCrossFilter(cf.column)}
                aria-label={`Remove filter on ${cf.column}`}
                className="rounded hover:text-rose-400 cursor-pointer"
              >
                <X className="h-3 w-3" />
              </button>
            </span>
          ))}
          <button
            type="button"
            onClick={clearCrossFilters}
            className="ml-auto rounded-md border border-amber-500/35 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-300 hover:bg-amber-500/20 cursor-pointer"
          >
            Clear all
          </button>
        </div>
      )}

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
      {orderedVisualizations.length === 0 ? (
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
          {orderedVisualizations.map(({ viz, layout }) => {
            const parsed = parseChartData(viz.data_json);
            const activeFilter = crossFilters.find((f) => f.column === viz.x_column)?.value ?? null;
            const isDragTarget = dragOverId === viz.id && draggedId !== viz.id;

            return (
              <div
                key={viz.id}
                draggable
                onDragStart={() => setDraggedId(viz.id)}
                onDragOver={(e) => {
                  e.preventDefault();
                  if (dragOverId !== viz.id) setDragOverId(viz.id);
                }}
                onDragLeave={() => {
                  if (dragOverId === viz.id) setDragOverId(null);
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  handleDropOnCard(viz.id);
                }}
                onDragEnd={() => {
                  setDraggedId(null);
                  setDragOverId(null);
                }}
                onClick={() => onOpenVisualization(viz)}
                className={`rounded-2xl border bg-white/75 dark:bg-black/30 p-4 transition cursor-pointer shadow-sm ${
                  layout.col_span === 2 ? 'lg:col-span-2' : 'lg:col-span-1'
                } ${
                  isDragTarget
                    ? 'border-cyan-400 ring-2 ring-cyan-400/40'
                    : 'border-slate-200 dark:border-white/10 hover:border-cyan-400/50'
                }`}
              >
                <div className="flex items-center justify-between gap-2 mb-2">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      title="Drag to reorder"
                      className="cursor-grab text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <GripVertical className="h-3.5 w-3.5" />
                    </span>
                    <div className="min-w-0">
                      <h3 className="truncate font-display text-xs font-bold text-slate-900 dark:text-white">
                        {viz.name}
                      </h3>
                      <p className="truncate font-mono text-[10px] text-slate-400">
                        {viz.chart_type.toUpperCase()} ·{' '}
                        {viz.x_column ? `${viz.x_column} vs ${viz.y_column}` : viz.y_column}
                      </p>
                    </div>
                  </div>

                  <div
                    className="flex items-center gap-1 shrink-0"
                    onClick={(e) => e.stopPropagation()}
                  >
                    <button
                      type="button"
                      onClick={() => exportSvgElementAsSvg(svgRefs.current[viz.id] ?? null, viz.name)}
                      title="Export SVG"
                      className="rounded p-1 text-slate-400 hover:bg-white/10 hover:text-cyan-400 cursor-pointer"
                    >
                      <Download className="h-3 w-3" />
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        void exportSvgElementAsPng(svgRefs.current[viz.id] ?? null, viz.name)
                      }
                      title="Export PNG"
                      className="rounded p-1 text-slate-400 hover:bg-white/10 hover:text-cyan-400 cursor-pointer"
                    >
                      <ImageIcon className="h-3 w-3" />
                    </button>
                    <button
                      type="button"
                      onClick={() => toggleColSpan(viz.id)}
                      title={layout.col_span === 2 ? 'Half width' : 'Full width'}
                      className="rounded p-1 text-slate-400 hover:bg-white/10 hover:text-cyan-400 cursor-pointer"
                    >
                      {layout.col_span === 2 ? (
                        <Minimize2 className="h-3 w-3" />
                      ) : (
                        <Maximize2 className="h-3 w-3" />
                      )}
                    </button>
                    <span className="rounded-md bg-cyan-500/10 border border-cyan-500/20 px-2 py-0.5 font-mono text-[10px] text-cyan-600 dark:text-cyan-300">
                      Live SQL
                    </span>
                  </div>
                </div>

                {errors[viz.id] && (
                  <p className="mb-2 rounded bg-rose-500/10 px-2 py-1 font-mono text-[10px] text-rose-400">
                    {errors[viz.id]}
                  </p>
                )}

                <ChartRenderer
                  ref={(el) => {
                    svgRefs.current[viz.id] = el;
                  }}
                  idPrefix={`dash-${viz.id}`}
                  chartType={viz.chart_type}
                  data={parsed}
                  compact
                  activeFilterValue={activeFilter}
                  onPointClick={
                    viz.x_column
                      ? (val) => toggleCrossFilter(viz.x_column, val)
                      : undefined
                  }
                />
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
