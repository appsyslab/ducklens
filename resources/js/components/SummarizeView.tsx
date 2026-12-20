import { Activity, AlertTriangle, BarChart3, CheckCircle2, KeyRound, Loader2, RefreshCw, ShieldCheck } from 'lucide-react';
import { useMemo } from 'react';
import type { HistogramBin, SummaryColumn, SummaryResult, TopValue } from '../types';

interface SummarizeViewProps {
  summary: SummaryResult | null;
  loading: boolean;
  label: string;
  samplePercent: number;
  onSamplePercentChange: (pct: number) => void;
  onRerun: () => void;
  onGenerateContract?: () => void;
  generatingContract?: boolean;
}

type QualityKind = 'all_null' | 'high_null' | 'constant' | 'unique_id' | 'skewed';

interface QualityBadge {
  kind: QualityKind;
  label: string;
  detail: string;
  className: string;
}

function parseNullPct(raw: string): number {
  const cleaned = raw.replace('%', '').trim();
  const num = Number.parseFloat(cleaned);
  return Number.isFinite(num) ? Math.min(100, Math.max(0, num)) : 0;
}

function detectQualityBadges(col: SummaryColumn): QualityBadge[] {
  const badges: QualityBadge[] = [];
  const nullPct = parseNullPct(col.null_percentage);
  const count = Number.parseFloat(col.count);
  const uniq = Number.parseFloat(col.approx_unique);

  if (nullPct >= 99.9) {
    badges.push({
      kind: 'all_null',
      label: '100% Null',
      detail: 'All values in this column are NULL.',
      className: 'border-rose-500/35 bg-rose-500/15 text-rose-700 dark:text-rose-300',
    });
  } else if (nullPct >= 30) {
    badges.push({
      kind: 'high_null',
      label: `High Null (${nullPct.toFixed(0)}%)`,
      detail: `${nullPct.toFixed(1)}% of rows are NULL.`,
      className: 'border-amber-500/35 bg-amber-500/15 text-amber-700 dark:text-amber-300',
    });
  }

  if (Number.isFinite(count) && count > 1 && Number.isFinite(uniq) && uniq === 1 && nullPct < 99.9) {
    badges.push({
      kind: 'constant',
      label: 'Constant',
      detail: 'Only 1 distinct value across all non-null rows.',
      className: 'border-amber-500/35 bg-amber-500/10 text-amber-700 dark:text-amber-300',
    });
  }

  if (
    Number.isFinite(count) &&
    count >= 10 &&
    Number.isFinite(uniq) &&
    nullPct === 0 &&
    uniq / count >= 0.98
  ) {
    badges.push({
      kind: 'unique_id',
      label: 'Unique Key',
      detail: 'Nearly all values are unique with 0% NULLs (likely an ID column).',
      className: 'border-indigo-500/35 bg-indigo-500/15 text-indigo-700 dark:text-indigo-300',
    });
  }

  const avg = Number.parseFloat(col.avg);
  const std = Number.parseFloat(col.std);
  const q25 = Number.parseFloat(col.q25);
  const q50 = Number.parseFloat(col.q50);
  const q75 = Number.parseFloat(col.q75);
  const maxV = Number.parseFloat(col.max);
  const minV = Number.parseFloat(col.min);

  const hasMeanSkew =
    Number.isFinite(avg) && Number.isFinite(std) && Number.isFinite(q50) && std > 0 && Math.abs(avg - q50) / std > 0.75;
  const iqr = q75 - q25;
  const hasOutlierTail =
    Number.isFinite(q25) &&
    Number.isFinite(q75) &&
    Number.isFinite(maxV) &&
    Number.isFinite(minV) &&
    iqr > 0 &&
    (maxV - q75 > iqr * 3.5 || q25 - minV > iqr * 3.5);

  if (hasMeanSkew || hasOutlierTail) {
    badges.push({
      kind: 'skewed',
      label: 'Skewed / Outliers',
      detail: 'Distribution has a long tail or strong skew relative to the median.',
      className: 'border-violet-500/35 bg-violet-500/15 text-violet-700 dark:text-violet-300',
    });
  }

  return badges;
}

function renderMiniHistogram(bins: HistogramBin[]) {
  const maxCount = Math.max(...bins.map((b) => b.count), 1);
  const svgW = 140;
  const svgH = 34;
  const gap = 2;
  const barW = Math.max(4, (svgW - gap * (bins.length - 1)) / bins.length);

  return (
    <svg
      width={svgW}
      height={svgH}
      viewBox={`0 0 ${svgW} ${svgH}`}
      className="block overflow-visible"
      role="img"
      aria-label="Numeric value histogram"
    >
      {bins.map((bin, idx) => {
        const h = bin.count > 0 ? Math.max(3, Math.round((bin.count / maxCount) * (svgH - 4))) : 1;
        const x = idx * (barW + gap);
        const y = svgH - h;
        return (
          <g key={`${bin.label}-${idx}`}>
            <rect
              x={x}
              y={y}
              width={barW}
              height={h}
              rx={1.5}
              className={
                bin.count > 0
                  ? 'fill-cyan-500/80 dark:fill-cyan-400/80 hover:fill-amber-400 transition-colors'
                  : 'fill-slate-300/40 dark:fill-white/10'
              }
            >
              <title>{`${bin.label}: ${bin.count.toLocaleString()} rows`}</title>
            </rect>
          </g>
        );
      })}
    </svg>
  );
}

function renderTopValues(topValues: TopValue[]) {
  const shown = topValues.slice(0, 3);
  const fullTooltip = topValues
    .map((tv) => `${tv.value || '(empty)'}: ${tv.count.toLocaleString()} (${tv.pct.toFixed(1)}%)`)
    .join('\n');

  return (
    <div className="w-40 space-y-1" title={fullTooltip}>
      {shown.map((tv, idx) => {
        const barPct = Math.max(4, Math.min(100, tv.pct));
        return (
          <div key={`${tv.value}-${idx}`} className="flex items-center gap-1.5 text-[10px] leading-tight">
            <span className="w-16 truncate font-mono text-slate-700 dark:text-slate-300">
              {tv.value || '(empty)'}
            </span>
            <div className="h-1.5 flex-1 rounded-full bg-slate-200 dark:bg-white/10 overflow-hidden">
              <div
                className="h-full rounded-full bg-indigo-500/80 dark:bg-indigo-400/80"
                style={{ width: `${barPct}%` }}
              />
            </div>
            <span className="w-8 text-right font-mono tabular-nums text-slate-500 dark:text-slate-400">
              {tv.pct.toFixed(0)}%
            </span>
          </div>
        );
      })}
    </div>
  );
}

function renderDistributionVisual(col: SummaryColumn) {
  if (col.histogram && col.histogram.length > 0) {
    return renderMiniHistogram(col.histogram);
  }

  if (col.top_values && col.top_values.length > 0) {
    return renderTopValues(col.top_values);
  }

  const minV = Number.parseFloat(col.min);
  const maxV = Number.parseFloat(col.max);
  const q25 = Number.parseFloat(col.q25);
  const q50 = Number.parseFloat(col.q50);
  const q75 = Number.parseFloat(col.q75);

  if (
    Number.isFinite(minV) &&
    Number.isFinite(maxV) &&
    maxV > minV &&
    Number.isFinite(q25) &&
    Number.isFinite(q50) &&
    Number.isFinite(q75)
  ) {
    const span = maxV - minV;
    const leftPct = Math.max(0, Math.min(100, ((q25 - minV) / span) * 100));
    const rightPct = Math.max(leftPct + 4, Math.min(100, ((q75 - minV) / span) * 100));
    const medPct = Math.max(0, Math.min(100, ((q50 - minV) / span) * 100));

    return (
      <div
        className="relative h-3 w-32 flex items-center"
        title={`Min: ${col.min} | Q25: ${col.q25} | Median: ${col.q50} | Q75: ${col.q75} | Max: ${col.max}`}
      >
        <div className="h-0.5 w-full bg-slate-300 dark:bg-white/15 rounded" />
        <div
          className="absolute h-2.5 rounded-sm bg-cyan-500/35 border border-cyan-400/70"
          style={{ left: `${leftPct}%`, width: `${Math.max(6, rightPct - leftPct)}%` }}
        />
        <div
          className="absolute h-3 w-0.5 bg-amber-400 shadow-[0_0_6px_rgba(251,191,36,0.9)]"
          style={{ left: `${medPct}%` }}
        />
      </div>
    );
  }

  const uniq = Number.parseFloat(col.approx_unique);
  const cnt = Number.parseFloat(col.count);
  if (Number.isFinite(uniq) && Number.isFinite(cnt) && cnt > 0) {
    const ratio = Math.min(100, Math.round((uniq / cnt) * 100));
    return (
      <div className="flex items-center gap-1.5 w-32" title={`${ratio}% unique values`}>
        <div className="h-1.5 flex-1 rounded-full bg-slate-200 dark:bg-white/10 overflow-hidden">
          <div
            className="h-full rounded-full bg-indigo-400"
            style={{ width: `${Math.max(ratio, 4)}%` }}
          />
        </div>
        <span className="font-mono text-[10px] text-slate-400 w-8 text-right">{ratio}%</span>
      </div>
    );
  }

  return <span className="text-slate-400">—</span>;
}

export default function SummarizeView({
  summary,
  loading,
  label,
  samplePercent,
  onSamplePercentChange,
  onRerun,
  onGenerateContract,
  generatingContract,
}: SummarizeViewProps) {
  const columnBadges = useMemo(() => {
    const map = new Map<string, QualityBadge[]>();
    for (const col of summary?.columns ?? []) {
      map.set(col.column_name, detectQualityBadges(col));
    }
    return map;
  }, [summary]);

  const qualityTotals = useMemo(() => {
    const counts = {
      highNull: 0,
      constant: 0,
      uniqueId: 0,
      skewed: 0,
    };
    for (const badges of columnBadges.values()) {
      for (const b of badges) {
        if (b.kind === 'all_null' || b.kind === 'high_null') counts.highNull++;
        if (b.kind === 'constant') counts.constant++;
        if (b.kind === 'unique_id') counts.uniqueId++;
        if (b.kind === 'skewed') counts.skewed++;
      }
    }
    return counts;
  }, [columnBadges]);

  const hasAnyQualityNote =
    qualityTotals.highNull > 0 ||
    qualityTotals.constant > 0 ||
    qualityTotals.uniqueId > 0 ||
    qualityTotals.skewed > 0;

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-white/[0.02] px-4 py-2.5 text-xs">
        <div className="flex items-center gap-2.5">
          <div className="h-6 w-6 rounded-md bg-cyan-500/15 border border-cyan-500/30 flex items-center justify-center text-cyan-500 dark:text-cyan-300">
            <Activity className="h-3.5 w-3.5" />
          </div>
          <span className="font-display font-semibold text-slate-900 dark:text-white">
            SUMMARIZE Telemetry
          </span>
          {label && (
            <span className="rounded-md border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 font-mono text-[11px] text-amber-700 dark:text-amber-300">
              {label}
            </span>
          )}
          {summary && (
            <span className="font-mono text-[11px] text-slate-500 dark:text-slate-400">
              {summary.columns.length} cols · {summary.duration_ms}ms ·{' '}
              {summary.sample_percent < 100 ? `${summary.sample_percent}% sample` : '100% full'}
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          <label className="text-[11px] text-slate-500 dark:text-slate-400">Scan:</label>
          <select
            value={samplePercent}
            onChange={(e) => onSamplePercentChange(Number(e.target.value))}
            className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 text-xs text-slate-800 dark:text-slate-200 focus:outline-none focus:border-cyan-400"
          >
            <option value={100}>Full (100%)</option>
            <option value={25}>Sample 25%</option>
            <option value={10}>Sample 10%</option>
            <option value={1}>Sample 1%</option>
          </select>
          <button
            type="button"
            onClick={onRerun}
            disabled={loading}
            className="inline-flex items-center gap-1.5 rounded-lg neon-cyan-btn disabled:opacity-50 px-3 py-1 text-xs font-semibold text-slate-950 transition cursor-pointer"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            {loading ? 'Profiling...' : 'Run Summarize'}
          </button>
          {onGenerateContract && summary && summary.columns.length > 0 && (
            <button
              type="button"
              onClick={onGenerateContract}
              disabled={generatingContract || loading}
              className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-500/40 bg-cyan-500/10 hover:bg-cyan-500/20 disabled:opacity-50 px-3 py-1 text-xs font-semibold text-cyan-700 dark:text-cyan-300 transition cursor-pointer"
            >
              <ShieldCheck className="h-3.5 w-3.5" />
              {generatingContract ? 'Generating...' : 'Generate Contract'}
            </button>
          )}
        </div>
      </div>

      {/* Source Warnings Banner */}
      {!loading && summary?.source_warnings && summary.source_warnings.length > 0 && (
        <div className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200">
          <div className="flex items-start gap-2">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
            <div className="min-w-0 space-y-0.5">
              <p className="font-semibold">
                {summary.source_warnings.length === 1
                  ? '1 workspace source could not be loaded for this session:'
                  : `${summary.source_warnings.length} workspace sources could not be loaded for this session:`}
              </p>
              <ul className="space-y-0.5 font-mono text-[11px]">
                {summary.source_warnings.map((w, idx) => (
                  <li key={`${w.name}-${idx}`} className="truncate" title={`${w.name}: ${w.error}`}>
                    <span className="font-semibold">{w.name}</span>: {w.error}
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </div>
      )}

      {/* Data-Quality Summary Strip */}
      {!loading && summary && summary.columns.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 border-b border-slate-200/80 dark:border-white/[0.07] bg-white/60 dark:bg-white/[0.015] px-4 py-2 text-[11px]">
          <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
            Data Quality:
          </span>
          {!hasAnyQualityNote ? (
            <span className="inline-flex items-center gap-1 rounded-md border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[10px] text-emerald-700 dark:text-emerald-300">
              <CheckCircle2 className="h-3 w-3" />
              No null, constant, or skew anomalies detected
            </span>
          ) : (
            <>
              {qualityTotals.highNull > 0 && (
                <span className="inline-flex items-center gap-1 rounded-md border border-rose-500/30 bg-rose-500/10 px-2 py-0.5 font-mono text-[10px] text-rose-700 dark:text-rose-300">
                  <AlertTriangle className="h-3 w-3" />
                  {qualityTotals.highNull} High-Null
                </span>
              )}
              {qualityTotals.constant > 0 && (
                <span className="inline-flex items-center gap-1 rounded-md border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] text-amber-700 dark:text-amber-300">
                  <AlertTriangle className="h-3 w-3" />
                  {qualityTotals.constant} Constant
                </span>
              )}
              {qualityTotals.uniqueId > 0 && (
                <span className="inline-flex items-center gap-1 rounded-md border border-indigo-500/30 bg-indigo-500/10 px-2 py-0.5 font-mono text-[10px] text-indigo-700 dark:text-indigo-300">
                  <KeyRound className="h-3 w-3" />
                  {qualityTotals.uniqueId} Unique Key
                </span>
              )}
              {qualityTotals.skewed > 0 && (
                <span className="inline-flex items-center gap-1 rounded-md border border-violet-500/30 bg-violet-500/10 px-2 py-0.5 font-mono text-[10px] text-violet-700 dark:text-violet-300">
                  <Activity className="h-3 w-3" />
                  {qualityTotals.skewed} Skewed / Outliers
                </span>
              )}
            </>
          )}
        </div>
      )}

      {loading ? (
        <div className="flex flex-1 flex-col items-center justify-center p-10 text-center">
          <div className="relative flex h-14 w-14 items-center justify-center mb-4">
            <div className="absolute inset-0 rounded-full border-2 border-cyan-500/20" />
            <div className="absolute inset-0 rounded-full border-2 border-transparent border-t-cyan-400 border-r-amber-400 animate-spin" />
            <Loader2 className="h-6 w-6 text-cyan-400 animate-spin" />
          </div>
          <p className="font-display text-sm font-semibold text-slate-800 dark:text-white">
            Running DuckDB SUMMARIZE...
          </p>
          <p className="mt-1 font-mono text-xs text-slate-500 dark:text-slate-400">
            Computing column statistics, histograms, top values, and quantiles
            {label ? ` for ${label}` : ''} ({samplePercent < 100 ? `${samplePercent}% sample` : '100% scan'})
          </p>
        </div>
      ) : !summary ? (
        <div className="flex flex-1 flex-col items-center justify-center p-10 text-center">
          <div className="h-12 w-12 rounded-2xl border border-cyan-500/20 bg-cyan-500/10 flex items-center justify-center text-cyan-400 mb-3">
            <BarChart3 className="h-6 w-6" />
          </div>
          <p className="font-display text-sm font-semibold text-slate-700 dark:text-slate-200">
            No column telemetry loaded
          </p>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400 max-w-sm">
            Click Summarize on any Local/S3 source or Databricks Unity Catalog table, or click &ldquo;Summarize SQL&rdquo; above.
          </p>
        </div>
      ) : (
        <div className="flex-1 overflow-auto">
          <table className="w-full border-collapse text-left text-xs">
            <thead className="sticky top-0 z-10 bg-slate-100/95 dark:bg-[#0b1121]/95 backdrop-blur-md border-b border-slate-200 dark:border-white/10">
              <tr>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">Column</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">Type</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300 w-36">Null %</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">
                  Distribution / Top Values
                </th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300 text-right">Distinct</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300 text-right">Count</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">Min</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">Max</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300 text-right">Avg</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300 text-right">Std</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">Q25 / Median / Q75</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200/60 dark:divide-white/[0.05]">
              {(summary?.columns ?? []).map((col) => {
                const nullPct = parseNullPct(col.null_percentage);
                const badges = columnBadges.get(col.column_name) ?? [];
                const barClass =
                  nullPct === 0
                    ? 'bg-gradient-to-r from-emerald-400 to-cyan-400 shadow-[0_0_8px_rgba(52,211,153,0.5)]'
                    : nullPct < 20
                      ? 'bg-gradient-to-r from-amber-400 to-orange-500 shadow-[0_0_8px_rgba(251,191,36,0.5)]'
                      : 'bg-gradient-to-r from-rose-500 to-pink-500 shadow-[0_0_8px_rgba(244,63,94,0.5)]';

                return (
                  <tr
                    key={col.column_name}
                    className="hover:bg-cyan-500/[0.05] dark:hover:bg-cyan-400/[0.05] transition-colors align-top"
                  >
                    <td className="px-3.5 py-2.5 whitespace-nowrap">
                      <div className="font-mono font-semibold text-slate-900 dark:text-white">
                        {col.column_name}
                      </div>
                      {badges.length > 0 && (
                        <div className="mt-1 flex flex-wrap gap-1">
                          {badges.map((b) => (
                            <span
                              key={b.kind}
                              title={b.detail}
                              className={`inline-block rounded border px-1.5 py-0.5 font-mono text-[9px] font-semibold ${b.className}`}
                            >
                              {b.label}
                            </span>
                          ))}
                        </div>
                      )}
                    </td>
                    <td className="px-3.5 py-2.5">
                      <span className="rounded-md bg-cyan-500/10 border border-cyan-500/20 px-1.5 py-0.5 font-mono text-[10px] text-cyan-700 dark:text-cyan-300">
                        {col.column_type}
                      </span>
                    </td>
                    <td className="px-3.5 py-2.5">
                      <div className="flex items-center gap-2">
                        <div className="h-1.5 flex-1 rounded-full bg-slate-200 dark:bg-white/10 overflow-hidden">
                          <div
                            className={`h-full rounded-full ${barClass}`}
                            style={{ width: `${Math.max(nullPct, nullPct > 0 ? 5 : 0)}%` }}
                          />
                        </div>
                        <span className="font-mono text-[11px] tabular-nums text-slate-600 dark:text-slate-300 w-12 text-right">
                          {col.null_percentage || '0%'}
                        </span>
                      </div>
                    </td>
                    <td className="px-3.5 py-2.5">{renderDistributionVisual(col)}</td>
                    <td className="px-3.5 py-2.5 font-mono tabular-nums text-right text-cyan-700 dark:text-cyan-300">
                      {col.approx_unique || '—'}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono tabular-nums text-right text-slate-700 dark:text-slate-300">
                      {col.count || '—'}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono text-slate-700 dark:text-slate-300 max-w-[140px] truncate" title={col.min}>
                      {col.min || '—'}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono text-slate-700 dark:text-slate-300 max-w-[140px] truncate" title={col.max}>
                      {col.max || '—'}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono tabular-nums text-right text-amber-700 dark:text-amber-300">
                      {col.avg || '—'}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono tabular-nums text-right text-slate-600 dark:text-slate-400">
                      {col.std || '—'}
                    </td>
                    <td className="px-3.5 py-2.5 font-mono text-[11px] text-slate-600 dark:text-slate-400 whitespace-nowrap">
                      {col.q25 || col.q50 || col.q75
                        ? `${col.q25 || '—'} / ${col.q50 || '—'} / ${col.q75 || '—'}`
                        : '—'}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
