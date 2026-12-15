import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  BarChart3,
  BookmarkPlus,
  Download,
  Hash,
  Image as ImageIcon,
  Layers,
  LineChart,
  ScatterChart,
  Trash2,
  TrendingUp,
} from 'lucide-react';
import { exportSvgElementAsPng, exportSvgElementAsSvg } from '../lib/chartExport';
import { apiFetch } from '../lib/csrf';
import type { QueryParam, QueryResult, Visualization } from '../types';
import ChartRenderer, {
  type ChartType,
  type KPIPayload,
  type MultiSeriesPayload,
  type ParsedChartData,
  type ScatterPayload,
  type SimplePoint,
  parseChartData,
} from './ChartRenderer';

interface VizConfig {
  series_column?: string;
  y_columns?: string[];
  size_column?: string;
  color_column?: string;
  label_column?: string;
  comparison_column?: string;
  prefix?: string;
  suffix?: string;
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

const CHART_TYPE_OPTIONS: { id: ChartType; label: string }[] = [
  { id: 'bar', label: 'Bar' },
  { id: 'stacked_bar', label: 'Stacked' },
  { id: 'line', label: 'Line' },
  { id: 'multi_line', label: 'Multi-Line' },
  { id: 'area', label: 'Area' },
  { id: 'scatter', label: 'Scatter' },
  { id: 'kpi', label: 'KPI' },
];

function toNum(v: unknown): number {
  const n = typeof v === 'number' ? v : Number.parseFloat(String(v ?? '0'));
  return Number.isFinite(n) ? n : 0;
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
  const svgRef = useRef<SVGSVGElement | null>(null);

  const [chartType, setChartType] = useState<ChartType>('bar');
  const [xCol, setXCol] = useState('');
  const [yCol, setYCol] = useState('');
  const [seriesCol, setSeriesCol] = useState('');
  const [yCols, setYCols] = useState<string[]>([]);
  const [sizeCol, setSizeCol] = useState('');
  const [labelCol, setLabelCol] = useState('');
  const [comparisonCol, setComparisonCol] = useState('');
  const [prefix, setPrefix] = useState('');
  const [suffix, setSuffix] = useState('');
  const [vizName, setVizName] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveErr, setSaveErr] = useState<string | null>(null);

  const numericColumns = useMemo(
    () =>
      columns.filter((c) =>
        /INT|DOUBLE|FLOAT|DECIMAL|HUGEINT|BIGINT|NUMERIC|REAL/i.test(c.type),
      ),
    [columns],
  );

  useEffect(() => {
    if (activeSavedViz) {
      setChartType(activeSavedViz.chart_type);
      setXCol(activeSavedViz.x_column);
      setYCol(activeSavedViz.y_column);
      setVizName(activeSavedViz.name);
      try {
        const cfg = JSON.parse(activeSavedViz.config_json || '{}') as VizConfig;
        setSeriesCol(cfg.series_column ?? cfg.color_column ?? '');
        setYCols(cfg.y_columns ?? []);
        setSizeCol(cfg.size_column ?? '');
        setLabelCol(cfg.label_column ?? '');
        setComparisonCol(cfg.comparison_column ?? '');
        setPrefix(cfg.prefix ?? '');
        setSuffix(cfg.suffix ?? '');
      } catch {
        setSeriesCol('');
        setYCols([]);
        setSizeCol('');
        setLabelCol('');
        setComparisonCol('');
        setPrefix('');
        setSuffix('');
      }
      return;
    }

    if (columns.length > 0) {
      if (!columns.some((c) => c.name === xCol)) {
        setXCol(columns[0].name);
      }
      if (!columns.some((c) => c.name === yCol)) {
        setYCol(numericColumns[0]?.name ?? columns[Math.min(1, columns.length - 1)].name);
      }
      if (yCols.length === 0 && numericColumns.length > 0) {
        setYCols(numericColumns.slice(0, 3).map((c) => c.name));
      }
    }
  }, [columns, activeSavedViz]);

  const currentConfig: VizConfig = useMemo(() => {
    const cfg: VizConfig = {};
    if (chartType === 'stacked_bar' || chartType === 'multi_line') {
      if (seriesCol) {
        cfg.series_column = seriesCol;
      } else if (yCols.length > 0) {
        cfg.y_columns = yCols;
      }
    } else if (chartType === 'scatter') {
      if (seriesCol) cfg.color_column = seriesCol;
      if (sizeCol) cfg.size_column = sizeCol;
      if (labelCol) cfg.label_column = labelCol;
    } else if (chartType === 'kpi') {
      if (comparisonCol) cfg.comparison_column = comparisonCol;
      if (prefix) cfg.prefix = prefix;
      if (suffix) cfg.suffix = suffix;
    }
    return cfg;
  }, [chartType, seriesCol, yCols, sizeCol, labelCol, comparisonCol, prefix, suffix]);

  const { parsedData, serializedData, hasData } = useMemo((): {
    parsedData: ParsedChartData;
    serializedData: string;
    hasData: boolean;
  } => {
    if (activeSavedViz && !queryResult) {
      const parsed = parseChartData(activeSavedViz.data_json);
      const nonEmpty =
        (parsed.kind === 'simple' && parsed.points.length > 0) ||
        (parsed.kind === 'multi_series' && parsed.payload.points.length > 0) ||
        (parsed.kind === 'scatter' && parsed.payload.points.length > 0) ||
        parsed.kind === 'kpi';
      return {
        parsedData: parsed,
        serializedData: activeSavedViz.data_json || '[]',
        hasData: nonEmpty,
      };
    }

    if (!queryResult || queryResult.rows.length === 0) {
      return {
        parsedData: { kind: 'simple', points: [] },
        serializedData: '[]',
        hasData: false,
      };
    }

    const colIdx = (name: string) => queryResult.columns.findIndex((c) => c.name === name);

    if (chartType === 'kpi') {
      const yIdx = colIdx(yCol);
      if (yIdx < 0) {
        return { parsedData: { kind: 'simple', points: [] }, serializedData: '[]', hasData: false };
      }
      const xIdx = colIdx(xCol);
      const compIdx = colIdx(comparisonCol);
      const lastRow = queryResult.rows[queryResult.rows.length - 1];
      const val = toNum(lastRow[yIdx]);
      const payload: KPIPayload = {
        mode: 'kpi',
        value: val,
        label: xIdx >= 0 && lastRow[xIdx] != null ? String(lastRow[xIdx]) : vizName || yCol,
        prefix: prefix || undefined,
        suffix: suffix || undefined,
      };
      if (compIdx >= 0 && lastRow[compIdx] != null) {
        const comp = toNum(lastRow[compIdx]);
        const delta = val - comp;
        payload.comparison = comp;
        payload.delta = delta;
        if (comp !== 0) {
          payload.delta_pct = Math.round((delta / Math.abs(comp)) * 1000) / 10;
        }
      }
      if (queryResult.rows.length > 1) {
        payload.sparkline = queryResult.rows.slice(-30).map((r) => toNum(r[yIdx]));
      }
      return {
        parsedData: { kind: 'kpi', payload },
        serializedData: JSON.stringify(payload),
        hasData: true,
      };
    }

    if (chartType === 'scatter') {
      const xIdx = colIdx(xCol);
      const yIdx = colIdx(yCol);
      if (xIdx < 0 || yIdx < 0) {
        return { parsedData: { kind: 'simple', points: [] }, serializedData: '[]', hasData: false };
      }
      const colorIdx = colIdx(seriesCol);
      const sizeIdx = colIdx(sizeCol);
      const lblIdx = colIdx(labelCol);
      const payload: ScatterPayload = {
        mode: 'scatter',
        points: queryResult.rows.slice(0, 400).map((row) => ({
          x: toNum(row[xIdx]),
          y: toNum(row[yIdx]),
          series: colorIdx >= 0 && row[colorIdx] != null ? String(row[colorIdx]) : undefined,
          size: sizeIdx >= 0 && row[sizeIdx] != null ? toNum(row[sizeIdx]) : undefined,
          label: lblIdx >= 0 && row[lblIdx] != null ? String(row[lblIdx]) : undefined,
        })),
      };
      return {
        parsedData: { kind: 'scatter', payload },
        serializedData: JSON.stringify(payload),
        hasData: payload.points.length > 0,
      };
    }

    if (chartType === 'stacked_bar' || chartType === 'multi_line') {
      const xIdx = colIdx(xCol);
      if (xIdx < 0) {
        return { parsedData: { kind: 'simple', points: [] }, serializedData: '[]', hasData: false };
      }
      const serIdx = colIdx(seriesCol);
      if (serIdx >= 0) {
        const yIdx = colIdx(yCol);
        if (yIdx < 0) {
          return { parsedData: { kind: 'simple', points: [] }, serializedData: '[]', hasData: false };
        }
        const seriesSet = new Set<string>();
        const labelOrder: string[] = [];
        const byLabel = new Map<string, Record<string, number>>();
        for (let i = 0; i < queryResult.rows.length; i++) {
          const row = queryResult.rows[i];
          const lbl = row[xIdx] == null ? `Row ${i + 1}` : String(row[xIdx]);
          const ser = row[serIdx] == null || String(row[serIdx]).trim() === '' ? '(null)' : String(row[serIdx]);
          if (!seriesSet.has(ser) && seriesSet.size >= 12) continue;
          seriesSet.add(ser);
          if (!byLabel.has(lbl)) {
            if (labelOrder.length >= 40) continue;
            labelOrder.push(lbl);
            byLabel.set(lbl, {});
          }
          const bucket = byLabel.get(lbl)!;
          bucket[ser] = (bucket[ser] ?? 0) + toNum(row[yIdx]);
        }
        const series = Array.from(seriesSet).sort();
        const payload: MultiSeriesPayload = {
          mode: 'multi_series',
          series,
          points: labelOrder.map((label) => ({ label, values: byLabel.get(label)! })),
        };
        return {
          parsedData: { kind: 'multi_series', payload },
          serializedData: JSON.stringify(payload),
          hasData: payload.points.length > 0,
        };
      }

      const activeYCols = (yCols.length > 0 ? yCols : yCol ? [yCol] : []).filter(
        (c) => colIdx(c) >= 0,
      );
      if (activeYCols.length === 0) {
        return { parsedData: { kind: 'simple', points: [] }, serializedData: '[]', hasData: false };
      }
      const payload: MultiSeriesPayload = {
        mode: 'multi_series',
        series: activeYCols,
        points: queryResult.rows.slice(0, 40).map((row, idx) => {
          const lbl = row[xIdx] == null ? `Row ${idx + 1}` : String(row[xIdx]);
          const values: Record<string, number> = {};
          for (const yc of activeYCols) {
            values[yc] = toNum(row[colIdx(yc)]);
          }
          return { label: lbl, values };
        }),
      };
      return {
        parsedData: { kind: 'multi_series', payload },
        serializedData: JSON.stringify(payload),
        hasData: payload.points.length > 0,
      };
    }

    // Legacy bar / line / area
    const xIdx = colIdx(xCol);
    const yIdx = colIdx(yCol);
    if (xIdx < 0 || yIdx < 0) {
      return { parsedData: { kind: 'simple', points: [] }, serializedData: '[]', hasData: false };
    }
    const pts: SimplePoint[] = queryResult.rows.slice(0, 40).map((row, idx) => ({
      label: row[xIdx] == null ? `Row ${idx + 1}` : String(row[xIdx]),
      value: toNum(row[yIdx]),
    }));
    return {
      parsedData: { kind: 'simple', points: pts },
      serializedData: JSON.stringify(pts),
      hasData: pts.length > 0,
    };
  }, [
    queryResult,
    activeSavedViz,
    chartType,
    xCol,
    yCol,
    seriesCol,
    yCols,
    sizeCol,
    labelCol,
    comparisonCol,
    prefix,
    suffix,
    vizName,
  ]);

  function toggleMultiYCol(colName: string) {
    setYCols((prev) =>
      prev.includes(colName)
        ? prev.length > 1
          ? prev.filter((c) => c !== colName)
          : prev
        : [...prev, colName],
    );
  }

  async function saveVisualization() {
    if (!vizName.trim() || !yCol || !hasData) return;
    if (chartType !== 'kpi' && !xCol) return;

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
          config_json: JSON.stringify(currentConfig),
          data_json: serializedData,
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

  const exportName = vizName.trim() || activeSavedViz?.name || `${chartType}-chart`;

  return (
    <div className="flex h-full flex-col overflow-auto p-4 gap-4">
      {/* Builder Controls */}
      <div className="flex flex-col gap-2.5 rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/70 dark:bg-black/25 px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="inline-flex flex-wrap rounded-lg border border-slate-200 dark:border-white/10 p-0.5 bg-white dark:bg-black/40">
            {CHART_TYPE_OPTIONS.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setChartType(t.id)}
                className={`inline-flex items-center gap-1 rounded-md px-2 py-1 text-[11px] font-semibold cursor-pointer ${
                  chartType === t.id
                    ? 'bg-cyan-500 text-slate-950'
                    : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'
                }`}
              >
                {t.id === 'bar' && <BarChart3 className="h-3 w-3" />}
                {t.id === 'stacked_bar' && <Layers className="h-3 w-3" />}
                {t.id === 'line' && <LineChart className="h-3 w-3" />}
                {t.id === 'multi_line' && <Activity className="h-3 w-3" />}
                {t.id === 'area' && <TrendingUp className="h-3 w-3" />}
                {t.id === 'scatter' && <ScatterChart className="h-3 w-3" />}
                {t.id === 'kpi' && <Hash className="h-3 w-3" />}
                {t.label}
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {hasData && (
              <div className="inline-flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => exportSvgElementAsSvg(svgRef.current, exportName)}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 text-[11px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-400 cursor-pointer"
                >
                  <Download className="h-3 w-3" />
                  SVG
                </button>
                <button
                  type="button"
                  onClick={() => void exportSvgElementAsPng(svgRef.current, exportName)}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 text-[11px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-400 cursor-pointer"
                >
                  <ImageIcon className="h-3 w-3" />
                  PNG
                </button>
              </div>
            )}

            <input
              type="text"
              value={vizName}
              onChange={(e) => setVizName(e.target.value)}
              placeholder="Visualization name..."
              className="w-40 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 text-xs focus:outline-none focus:border-cyan-400"
            />
            <button
              type="button"
              onClick={() => void saveVisualization()}
              disabled={saving || !vizName.trim() || !hasData}
              className="inline-flex items-center gap-1.5 rounded-lg neon-amber-btn disabled:opacity-40 px-3 py-1 text-xs font-semibold text-slate-950 cursor-pointer"
            >
              <BookmarkPlus className="h-3.5 w-3.5" />
              {saving ? 'Saving...' : 'Save to Workspace'}
            </button>
          </div>
        </div>

        {/* Column selectors */}
        {columns.length > 0 && (
          <div className="flex flex-wrap items-center gap-2">
            {chartType !== 'kpi' && (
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
            )}

            <select
              value={yCol}
              onChange={(e) => setYCol(e.target.value)}
              className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
            >
              {columns.map((c) => (
                <option key={c.name} value={c.name}>
                  {chartType === 'kpi' ? `Value: ${c.name}` : `Y: ${c.name}`}
                </option>
              ))}
            </select>

            {(chartType === 'stacked_bar' || chartType === 'multi_line') && (
              <>
                <select
                  value={seriesCol}
                  onChange={(e) => setSeriesCol(e.target.value)}
                  className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
                >
                  <option value="">Series: Multiple Y columns</option>
                  {columns.map((c) => (
                    <option key={c.name} value={c.name}>
                      Group by: {c.name}
                    </option>
                  ))}
                </select>

                {!seriesCol && numericColumns.length > 0 && (
                  <div className="flex flex-wrap items-center gap-1">
                    {numericColumns.map((c) => {
                      const active = yCols.includes(c.name);
                      return (
                        <button
                          key={c.name}
                          type="button"
                          onClick={() => toggleMultiYCol(c.name)}
                          className={`rounded-md border px-2 py-0.5 font-mono text-[10px] cursor-pointer ${
                            active
                              ? 'border-cyan-400 bg-cyan-500/20 text-cyan-700 dark:text-cyan-300'
                              : 'border-slate-300 dark:border-white/10 text-slate-500 dark:text-slate-400'
                          }`}
                        >
                          {c.name}
                        </button>
                      );
                    })}
                  </div>
                )}
              </>
            )}

            {chartType === 'scatter' && (
              <>
                <select
                  value={seriesCol}
                  onChange={(e) => setSeriesCol(e.target.value)}
                  className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
                >
                  <option value="">Color: None</option>
                  {columns.map((c) => (
                    <option key={c.name} value={c.name}>
                      Color: {c.name}
                    </option>
                  ))}
                </select>
                <select
                  value={sizeCol}
                  onChange={(e) => setSizeCol(e.target.value)}
                  className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
                >
                  <option value="">Size: Fixed</option>
                  {numericColumns.map((c) => (
                    <option key={c.name} value={c.name}>
                      Size: {c.name}
                    </option>
                  ))}
                </select>
                <select
                  value={labelCol}
                  onChange={(e) => setLabelCol(e.target.value)}
                  className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
                >
                  <option value="">Label: None</option>
                  {columns.map((c) => (
                    <option key={c.name} value={c.name}>
                      Label: {c.name}
                    </option>
                  ))}
                </select>
              </>
            )}

            {chartType === 'kpi' && (
              <>
                <select
                  value={comparisonCol}
                  onChange={(e) => setComparisonCol(e.target.value)}
                  className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-mono text-xs"
                >
                  <option value="">Comparison: None</option>
                  {numericColumns.map((c) => (
                    <option key={c.name} value={c.name}>
                      Compare: {c.name}
                    </option>
                  ))}
                </select>
                <input
                  type="text"
                  value={prefix}
                  onChange={(e) => setPrefix(e.target.value)}
                  placeholder="Prefix ($)"
                  className="w-20 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2 py-1 font-mono text-xs"
                />
                <input
                  type="text"
                  value={suffix}
                  onChange={(e) => setSuffix(e.target.value)}
                  placeholder="Suffix (%)"
                  className="w-20 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2 py-1 font-mono text-xs"
                />
              </>
            )}
          </div>
        )}
      </div>

      {saveErr && (
        <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-400">
          {saveErr}
        </div>
      )}

      {/* Chart Canvas */}
      {!hasData ? (
        <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-slate-300 dark:border-white/15 p-8 text-center">
          <BarChart3 className="h-7 w-7 text-cyan-400/70 mb-2" />
          <p className="font-display text-sm font-semibold text-slate-700 dark:text-slate-200">
            Run a SQL query to visualize results
          </p>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
            Choose a chart type and columns to render a chart, export SVG/PNG, or save it to your workspace.
          </p>
        </div>
      ) : (
        <div className="rounded-2xl border border-slate-200 dark:border-white/10 bg-white/70 dark:bg-black/30 p-4">
          <ChartRenderer
            ref={svgRef}
            idPrefix="chartview"
            chartType={chartType}
            data={parsedData}
          />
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
                    {v.chart_type.toUpperCase()} · {v.x_column ? `${v.x_column} vs ${v.y_column}` : v.y_column}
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
