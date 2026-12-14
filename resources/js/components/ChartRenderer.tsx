import { forwardRef } from 'react';
import type { Visualization } from '../types';

export type ChartType = Visualization['chart_type'];

export interface SimplePoint {
  label: string;
  value: number;
}

export interface MultiSeriesPoint {
  label: string;
  values: Record<string, number>;
}

export interface MultiSeriesPayload {
  mode: 'multi_series';
  series: string[];
  points: MultiSeriesPoint[];
}

export interface ScatterPoint {
  x: number;
  y: number;
  label?: string;
  series?: string;
  size?: number;
}

export interface ScatterPayload {
  mode: 'scatter';
  points: ScatterPoint[];
}

export interface KPIPayload {
  mode: 'kpi';
  value: number;
  label?: string;
  comparison?: number;
  delta?: number;
  delta_pct?: number;
  prefix?: string;
  suffix?: string;
  decimals?: number;
  sparkline?: number[];
}

export type ParsedChartData =
  | { kind: 'simple'; points: SimplePoint[] }
  | { kind: 'multi_series'; payload: MultiSeriesPayload }
  | { kind: 'scatter'; payload: ScatterPayload }
  | { kind: 'kpi'; payload: KPIPayload };

export const CHART_SERIES_COLORS = [
  '#22d3ee',
  '#fbbf24',
  '#a78bfa',
  '#34d399',
  '#fb7185',
  '#60a5fa',
  '#f97316',
  '#2dd4bf',
];

export function parseChartData(rawJson: string | undefined | null): ParsedChartData {
  if (!rawJson || !rawJson.trim()) {
    return { kind: 'simple', points: [] };
  }
  try {
    const parsed = JSON.parse(rawJson) as unknown;
    if (Array.isArray(parsed)) {
      return { kind: 'simple', points: parsed as SimplePoint[] };
    }
    if (parsed && typeof parsed === 'object') {
      const obj = parsed as { mode?: string };
      if (obj.mode === 'multi_series') {
        return { kind: 'multi_series', payload: parsed as MultiSeriesPayload };
      }
      if (obj.mode === 'scatter') {
        return { kind: 'scatter', payload: parsed as ScatterPayload };
      }
      if (obj.mode === 'kpi') {
        return { kind: 'kpi', payload: parsed as KPIPayload };
      }
    }
  } catch {
    // Fall through to empty simple payload.
  }
  return { kind: 'simple', points: [] };
}

function formatAxisTick(v: number): string {
  const abs = Math.abs(v);
  if (abs >= 1e9) return `${(v / 1e9).toFixed(1)}B`;
  if (abs >= 1e6) return `${(v / 1e6).toFixed(1)}M`;
  if (abs >= 1e3) return `${(v / 1e3).toFixed(1)}k`;
  if (Number.isInteger(v)) return String(v);
  return v.toFixed(1);
}

function formatKpiValue(v: number, decimals?: number): string {
  if (typeof decimals === 'number' && decimals >= 0 && decimals <= 6) {
    return v.toLocaleString(undefined, {
      minimumFractionDigits: decimals,
      maximumFractionDigits: decimals,
    });
  }
  const abs = Math.abs(v);
  if (abs >= 1e9) return `${(v / 1e9).toFixed(2)}B`;
  if (abs >= 1e6) return `${(v / 1e6).toFixed(2)}M`;
  return v.toLocaleString(undefined, { maximumFractionDigits: 2 });
}

interface ChartRendererProps {
  idPrefix: string;
  chartType: ChartType;
  data: ParsedChartData;
  compact?: boolean;
  activeFilterValue?: string | null;
  onPointClick?: (value: string) => void;
}

const ChartRenderer = forwardRef<SVGSVGElement, ChartRendererProps>(function ChartRenderer(
  { idPrefix, chartType, data, compact = false, activeFilterValue = null, onPointClick },
  ref,
) {
  const width = compact ? 440 : 760;
  const height = compact ? 175 : 255;

  // KPI Card rendered as pure SVG so SVG/PNG export works cleanly.
  if (chartType === 'kpi') {
    let kpi: KPIPayload | null = null;
    if (data.kind === 'kpi') {
      kpi = data.payload;
    } else if (data.kind === 'simple' && data.points.length > 0) {
      const last = data.points[data.points.length - 1];
      kpi = {
        mode: 'kpi',
        value: last.value,
        label: last.label,
        sparkline: data.points.length > 1 ? data.points.map((p) => p.value) : undefined,
      };
    }

    if (!kpi) {
      return (
        <div className="flex h-40 items-center justify-center text-xs text-slate-400">
          No KPI value available.
        </div>
      );
    }

    const formatted = `${kpi.prefix ?? ''}${formatKpiValue(kpi.value, kpi.decimals)}${kpi.suffix ?? ''}`;
    const hasDelta = typeof kpi.delta === 'number';
    const isPositive = (kpi.delta ?? 0) >= 0;
    const spark = kpi.sparkline ?? [];
    const sparkMin = spark.length > 0 ? Math.min(...spark) : 0;
    const sparkMax = spark.length > 0 ? Math.max(...spark) : 1;
    const sparkRange = Math.max(sparkMax - sparkMin, 1e-9);
    const sparkW = width - 48;
    const sparkTop = compact ? 112 : 155;
    const sparkH = compact ? 44 : 74;
    const sparkPts = spark
      .map((v, i) => {
        const x = 24 + (spark.length === 1 ? sparkW / 2 : (i / (spark.length - 1)) * sparkW);
        const y = sparkTop + sparkH - ((v - sparkMin) / sparkRange) * sparkH;
        return `${x},${y}`;
      })
      .join(' ');

    return (
      <svg
        ref={ref}
        viewBox={`0 0 ${width} ${height}`}
        className={compact ? 'w-full h-44' : 'w-full h-64'}
      >
        <defs>
          <linearGradient id={`kpiSpark-${idPrefix}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.35" />
            <stop offset="100%" stopColor="#22d3ee" stopOpacity="0.02" />
          </linearGradient>
        </defs>
        <text
          x={24}
          y={compact ? 30 : 38}
          className="fill-slate-400 font-mono text-[11px] uppercase"
        >
          {(kpi.label || 'Metric').slice(0, 48)}
        </text>
        <text
          x={24}
          y={compact ? 74 : 98}
          fill="#22d3ee"
          fontSize={compact ? 36 : 48}
          fontWeight="700"
          className="kpi-value"
        >
          {formatted}
        </text>
        {hasDelta && (
          <text
            x={24}
            y={compact ? 98 : 130}
            fill={isPositive ? '#34d399' : '#fb7185'}
            fontSize={compact ? 12 : 14}
            fontWeight="600"
          >
            {`${isPositive ? '▲ +' : '▼ '}${formatKpiValue(kpi.delta ?? 0, kpi.decimals)}${
              typeof kpi.delta_pct === 'number'
                ? ` (${isPositive ? '+' : ''}${kpi.delta_pct.toFixed(1)}%)`
                : ''
            }`}
          </text>
        )}
        {spark.length > 1 && (
          <>
            <polygon
              points={`24,${sparkTop + sparkH} ${sparkPts} ${24 + sparkW},${sparkTop + sparkH}`}
              fill={`url(#kpiSpark-${idPrefix})`}
            />
            <polyline
              fill="none"
              stroke="#22d3ee"
              strokeWidth="2.2"
              strokeLinejoin="round"
              points={sparkPts}
            />
          </>
        )}
      </svg>
    );
  }

  // Scatter plot
  if (chartType === 'scatter') {
    const pts: ScatterPoint[] =
      data.kind === 'scatter'
        ? data.payload.points
        : data.kind === 'simple'
          ? data.points.map((p, i) => ({
              x: Number.isFinite(Number(p.label)) ? Number(p.label) : i + 1,
              y: p.value,
              label: p.label,
            }))
          : [];

    if (pts.length === 0) {
      return (
        <div className="flex h-40 items-center justify-center text-xs text-slate-400">
          No scatter points to display.
        </div>
      );
    }

    const padL = compact ? 44 : 58;
    const padR = 20;
    const padT = 22;
    const padB = compact ? 32 : 42;
    const innerW = width - padL - padR;
    const innerH = height - padT - padB;

    const minX = Math.min(...pts.map((p) => p.x));
    const maxX = Math.max(...pts.map((p) => p.x));
    const rangeX = Math.max(maxX - minX, 1e-9);
    const minY = Math.min(...pts.map((p) => p.y));
    const maxY = Math.max(...pts.map((p) => p.y));
    const rangeY = Math.max(maxY - minY, 1e-9);

    const seriesList = Array.from(new Set(pts.map((p) => p.series || 'Series 1')));
    const maxSize = Math.max(...pts.map((p) => p.size ?? 0), 0);

    return (
      <svg
        ref={ref}
        viewBox={`0 0 ${width} ${height}`}
        className={compact ? 'w-full h-44 overflow-visible' : 'w-full h-64 overflow-visible'}
      >
        {/* Legend when multiple series exist */}
        {seriesList.length > 1 && (
          <g>
            {seriesList.slice(0, 6).map((ser, idx) => (
              <g key={ser} transform={`translate(${padL + idx * 96}, 10)`}>
                <circle
                  cx={4}
                  cy={-3}
                  r={3.5}
                  fill={CHART_SERIES_COLORS[idx % CHART_SERIES_COLORS.length]}
                />
                <text x={11} y={0} className="fill-slate-400 font-mono text-[9px]">
                  {ser.slice(0, 12)}
                </text>
              </g>
            ))}
          </g>
        )}

        {/* Y gridlines */}
        {[0, 0.5, 1].map((f) => {
          const y = padT + innerH - f * innerH;
          const tv = minY + f * rangeY;
          return (
            <g key={`y-${f}`}>
              <line
                x1={padL}
                x2={width - padR}
                y1={y}
                y2={y}
                stroke="currentColor"
                strokeOpacity="0.1"
                strokeDasharray="3 3"
              />
              <text x={padL - 8} y={y + 3} textAnchor="end" className="fill-slate-400 font-mono text-[9px]">
                {formatAxisTick(tv)}
              </text>
            </g>
          );
        })}

        {/* X gridlines */}
        {[0, 0.5, 1].map((f) => {
          const x = padL + f * innerW;
          const tv = minX + f * rangeX;
          return (
            <g key={`x-${f}`}>
              <line
                x1={x}
                x2={x}
                y1={padT}
                y2={padT + innerH}
                stroke="currentColor"
                strokeOpacity="0.08"
              />
              <text
                x={x}
                y={height - 10}
                textAnchor="middle"
                className="fill-slate-400 font-mono text-[9px]"
              >
                {formatAxisTick(tv)}
              </text>
            </g>
          );
        })}

        {pts.map((pt, i) => {
          const cx = padL + ((pt.x - minX) / rangeX) * innerW;
          const cy = padT + innerH - ((pt.y - minY) / rangeY) * innerH;
          const sIdx = Math.max(0, seriesList.indexOf(pt.series || 'Series 1'));
          const color = CHART_SERIES_COLORS[sIdx % CHART_SERIES_COLORS.length];
          const r =
            maxSize > 0 && pt.size && pt.size > 0
              ? 3.5 + (pt.size / maxSize) * 7.5
              : compact
                ? 3.5
                : 4.5;
          const clickVal = pt.label ?? String(pt.x);
          const dimmed = activeFilterValue && activeFilterValue !== clickVal;
          return (
            <circle
              key={i}
              cx={cx}
              cy={cy}
              r={r}
              fill={color}
              fillOpacity={dimmed ? 0.25 : 0.85}
              stroke="#050811"
              strokeWidth="1"
              className={onPointClick ? 'cursor-pointer' : undefined}
              onClick={(e) => {
                if (!onPointClick) return;
                e.stopPropagation();
                onPointClick(clickVal);
              }}
            >
              <title>
                {`${pt.label ? `${pt.label} · ` : ''}${pt.series ? `[${pt.series}] ` : ''}(${pt.x}, ${pt.y})`}
              </title>
            </circle>
          );
        })}
      </svg>
    );
  }

  // Stacked bar & Multi-series line
  if (chartType === 'stacked_bar' || chartType === 'multi_line') {
    let series: string[] = [];
    let pts: MultiSeriesPoint[] = [];

    if (data.kind === 'multi_series') {
      series = data.payload.series;
      pts = data.payload.points;
    } else if (data.kind === 'simple' && data.points.length > 0) {
      series = ['value'];
      pts = data.points.map((p) => ({ label: p.label, values: { value: p.value } }));
    }

    if (pts.length === 0 || series.length === 0) {
      return (
        <div className="flex h-40 items-center justify-center text-xs text-slate-400">
          No multi-series data to display.
        </div>
      );
    }

    const padL = compact ? 44 : 58;
    const padR = 20;
    const padT = 28;
    const padB = compact ? 32 : 46;
    const innerW = width - padL - padR;
    const innerH = height - padT - padB;

    let maxVal = 1;
    let minVal = 0;
    if (chartType === 'stacked_bar') {
      maxVal = Math.max(
        ...pts.map((p) => series.reduce((sum, s) => sum + Math.max(0, p.values[s] ?? 0), 0)),
        1,
      );
      minVal = 0;
    } else {
      const allVals = pts.flatMap((p) => series.map((s) => p.values[s] ?? 0));
      maxVal = Math.max(...allVals, 1);
      minVal = Math.min(...allVals, 0);
    }
    const range = Math.max(maxVal - minVal, 1e-9);

    return (
      <svg
        ref={ref}
        viewBox={`0 0 ${width} ${height}`}
        className={compact ? 'w-full h-44 overflow-visible' : 'w-full h-64 overflow-visible'}
      >
        {/* Top legend */}
        <g>
          {series.slice(0, 6).map((ser, idx) => (
            <g key={ser} transform={`translate(${padL + idx * (compact ? 68 : 108)}, 12)`}>
              <rect
                x={0}
                y={-7}
                width={8}
                height={8}
                rx={2}
                fill={CHART_SERIES_COLORS[idx % CHART_SERIES_COLORS.length]}
              />
              <text x={12} y={0} className="fill-slate-400 font-mono text-[9px]">
                {ser.slice(0, compact ? 9 : 14)}
              </text>
            </g>
          ))}
        </g>

        {/* Horizontal gridlines */}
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
              <text x={padL - 8} y={y + 3} textAnchor="end" className="fill-slate-400 font-mono text-[9px]">
                {formatAxisTick(tickVal)}
              </text>
            </g>
          );
        })}

        {chartType === 'stacked_bar' &&
          pts.map((p, i) => {
            const slot = innerW / pts.length;
            const barW = Math.max(8, Math.min(40, slot * 0.65));
            const x = padL + i * slot + (slot - barW) / 2;
            let running = 0;
            const dimmed = activeFilterValue && activeFilterValue !== p.label;

            return (
              <g key={i}>
                {series.map((ser, sIdx) => {
                  const val = Math.max(0, p.values[ser] ?? 0);
                  if (val <= 0) return null;
                  const segH = Math.max(1.5, (val / range) * innerH);
                  const y = padT + innerH - ((running + val) / range) * innerH;
                  running += val;
                  return (
                    <rect
                      key={ser}
                      x={x}
                      y={y}
                      width={barW}
                      height={segH}
                      rx={2}
                      fill={CHART_SERIES_COLORS[sIdx % CHART_SERIES_COLORS.length]}
                      fillOpacity={dimmed ? 0.3 : 0.9}
                      className={onPointClick ? 'cursor-pointer' : undefined}
                      onClick={(e) => {
                        if (!onPointClick) return;
                        e.stopPropagation();
                        onPointClick(p.label);
                      }}
                    >
                      <title>{`${p.label} · ${ser}: ${val}`}</title>
                    </rect>
                  );
                })}
                {pts.length <= (compact ? 10 : 16) && (
                  <text
                    x={x + barW / 2}
                    y={height - 10}
                    textAnchor="middle"
                    className="fill-slate-400 font-mono text-[9px]"
                  >
                    {p.label.slice(0, compact ? 8 : 11)}
                  </text>
                )}
              </g>
            );
          })}

        {chartType === 'multi_line' && (
          <>
            {series.map((ser, sIdx) => {
              const color = CHART_SERIES_COLORS[sIdx % CHART_SERIES_COLORS.length];
              const poly = pts
                .map((p, i) => {
                  const x =
                    padL + (pts.length === 1 ? innerW / 2 : (i / (pts.length - 1)) * innerW);
                  const y = padT + innerH - (((p.values[ser] ?? 0) - minVal) / range) * innerH;
                  return `${x},${y}`;
                })
                .join(' ');
              return (
                <g key={ser}>
                  <polyline
                    fill="none"
                    stroke={color}
                    strokeWidth="2.2"
                    strokeLinejoin="round"
                    points={poly}
                  />
                  {pts.map((p, i) => {
                    const x =
                      padL + (pts.length === 1 ? innerW / 2 : (i / (pts.length - 1)) * innerW);
                    const val = p.values[ser] ?? 0;
                    const y = padT + innerH - ((val - minVal) / range) * innerH;
                    const dimmed = activeFilterValue && activeFilterValue !== p.label;
                    return (
                      <circle
                        key={i}
                        cx={x}
                        cy={y}
                        r={compact ? 2.8 : 3.5}
                        fill={color}
                        fillOpacity={dimmed ? 0.3 : 1}
                        stroke="#050811"
                        strokeWidth="1"
                        className={onPointClick ? 'cursor-pointer' : undefined}
                        onClick={(e) => {
                          if (!onPointClick) return;
                          e.stopPropagation();
                          onPointClick(p.label);
                        }}
                      >
                        <title>{`${p.label} · ${ser}: ${val}`}</title>
                      </circle>
                    );
                  })}
                </g>
              );
            })}
            {pts.length <= (compact ? 10 : 14) &&
              pts.map((p, i) => {
                const x =
                  padL + (pts.length === 1 ? innerW / 2 : (i / (pts.length - 1)) * innerW);
                return (
                  <text
                    key={i}
                    x={x}
                    y={height - 10}
                    textAnchor="middle"
                    className="fill-slate-400 font-mono text-[9px]"
                  >
                    {p.label.slice(0, compact ? 8 : 10)}
                  </text>
                );
              })}
          </>
        )}
      </svg>
    );
  }

  // Legacy bar / line / area
  const points: SimplePoint[] =
    data.kind === 'simple'
      ? data.points
      : data.kind === 'multi_series'
        ? data.payload.points.map((p) => ({
            label: p.label,
            value: Object.values(p.values)[0] ?? 0,
          }))
        : [];

  if (points.length === 0) {
    return (
      <div className="flex h-40 items-center justify-center text-xs text-slate-400">
        No data points to display.
      </div>
    );
  }

  const maxVal = Math.max(...points.map((p) => p.value), 1);
  const minVal = Math.min(...points.map((p) => p.value), 0);
  const range = Math.max(maxVal - minVal, 1e-9);

  const padL = compact ? 44 : 58;
  const padR = 20;
  const padT = 18;
  const padB = compact ? 30 : 46;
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
    <svg
      ref={ref}
      viewBox={`0 0 ${width} ${height}`}
      className={compact ? 'w-full h-44 overflow-visible' : 'w-full h-64 overflow-visible'}
    >
      <defs>
        <linearGradient id={`barGrad-${idPrefix}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.95" />
          <stop offset="100%" stopColor="#6366f1" stopOpacity="0.45" />
        </linearGradient>
        <linearGradient id={`areaGrad-${idPrefix}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#22d3ee" stopOpacity="0.4" />
          <stop offset="100%" stopColor="#22d3ee" stopOpacity="0.02" />
        </linearGradient>
      </defs>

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
            <text x={padL - 8} y={y + 3} textAnchor="end" className="fill-slate-400 font-mono text-[9px]">
              {formatAxisTick(tickVal)}
            </text>
          </g>
        );
      })}

      {chartType === 'bar' &&
        points.map((p, i) => {
          const slot = innerW / points.length;
          const barW = Math.max(6, Math.min(44, slot * 0.65));
          const x = padL + i * slot + (slot - barW) / 2;
          const h = Math.max(2, ((p.value - minVal) / range) * innerH);
          const y = padT + innerH - h;
          const dimmed = activeFilterValue && activeFilterValue !== p.label;
          return (
            <g key={i}>
              <rect
                x={x}
                y={y}
                width={barW}
                height={h}
                rx={4}
                fill={`url(#barGrad-${idPrefix})`}
                fillOpacity={dimmed ? 0.3 : 1}
                className={onPointClick ? 'cursor-pointer' : undefined}
                onClick={(e) => {
                  if (!onPointClick) return;
                  e.stopPropagation();
                  onPointClick(p.label);
                }}
              >
                <title>{`${p.label}: ${p.value}`}</title>
              </rect>
              {points.length <= (compact ? 10 : 16) && (
                <text
                  x={x + barW / 2}
                  y={height - 12}
                  textAnchor="middle"
                  className="fill-slate-400 font-mono text-[9px]"
                >
                  {p.label.slice(0, compact ? 8 : 11)}
                </text>
              )}
            </g>
          );
        })}

      {chartType === 'area' && points.length > 1 && (
        <polygon
          points={`${padL},${padT + innerH} ${polylinePoints} ${width - padR},${padT + innerH}`}
          fill={`url(#areaGrad-${idPrefix})`}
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
            const x = padL + (points.length === 1 ? innerW / 2 : (i / (points.length - 1)) * innerW);
            const y = padT + innerH - ((p.value - minVal) / range) * innerH;
            const dimmed = activeFilterValue && activeFilterValue !== p.label;
            return (
              <g key={i}>
                <circle
                  cx={x}
                  cy={y}
                  r={compact ? 3 : 3.5}
                  fill="#fbbf24"
                  fillOpacity={dimmed ? 0.3 : 1}
                  stroke="#050811"
                  strokeWidth="1.5"
                  className={onPointClick ? 'cursor-pointer' : undefined}
                  onClick={(e) => {
                    if (!onPointClick) return;
                    e.stopPropagation();
                    onPointClick(p.label);
                  }}
                >
                  <title>{`${p.label}: ${p.value}`}</title>
                </circle>
                {points.length <= (compact ? 10 : 14) && (
                  <text
                    x={x}
                    y={height - 12}
                    textAnchor="middle"
                    className="fill-slate-400 font-mono text-[9px]"
                  >
                    {p.label.slice(0, compact ? 8 : 10)}
                  </text>
                )}
              </g>
            );
          })}
        </>
      )}
    </svg>
  );
});

export default ChartRenderer;
