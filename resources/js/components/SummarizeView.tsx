import { Activity, BarChart3, Loader2, RefreshCw } from 'lucide-react';
import type { SummaryResult } from '../types';

interface SummarizeViewProps {
  summary: SummaryResult | null;
  loading: boolean;
  label: string;
  samplePercent: number;
  onSamplePercentChange: (pct: number) => void;
  onRerun: () => void;
}

function parseNullPct(raw: string): number {
  const cleaned = raw.replace('%', '').trim();
  const num = Number.parseFloat(cleaned);
  return Number.isFinite(num) ? Math.min(100, Math.max(0, num)) : 0;
}

function renderDistributionSpark(col: SummaryResult['columns'][number]) {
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
        className="relative h-3 w-28 flex items-center"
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
      <div className="flex items-center gap-1.5 w-28" title={`${ratio}% unique values`}>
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
}: SummarizeViewProps) {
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
        </div>
      </div>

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
            Computing column statistics, null rates, and quantiles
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
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300 w-40">Null %</th>
                <th className="px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-300">Distribution</th>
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
                const barClass =
                  nullPct === 0
                    ? 'bg-gradient-to-r from-emerald-400 to-cyan-400 shadow-[0_0_8px_rgba(52,211,153,0.5)]'
                    : nullPct < 20
                      ? 'bg-gradient-to-r from-amber-400 to-orange-500 shadow-[0_0_8px_rgba(251,191,36,0.5)]'
                      : 'bg-gradient-to-r from-rose-500 to-pink-500 shadow-[0_0_8px_rgba(244,63,94,0.5)]';

                return (
                  <tr
                    key={col.column_name}
                    className="hover:bg-cyan-500/[0.05] dark:hover:bg-cyan-400/[0.05] transition-colors"
                  >
                    <td className="px-3.5 py-2.5 font-mono font-semibold text-slate-900 dark:text-white whitespace-nowrap">
                      {col.column_name}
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
                    <td className="px-3.5 py-2.5">{renderDistributionSpark(col)}</td>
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
