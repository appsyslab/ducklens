import { AlertTriangle, CheckCircle2, Trash2, XCircle } from 'lucide-react';
import { useState } from 'react';
import type { TelemetryEvent } from '../../types';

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

export interface EventsStreamCardProps {
  events: TelemetryEvent[];
  slowQueryThresholdMs: number;
  onClearEvents: () => void;
}

export default function EventsStreamCard({
  events,
  slowQueryThresholdMs,
  onClearEvents,
}: EventsStreamCardProps) {
  const [filter, setFilter] = useState<string>('all');
  const visibleEvents =
    filter === 'all' ? events : events.filter((ev) => ev.kind === filter);

  return (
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
              onClick={onClearEvents}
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
            Slow DuckDB queries (≥{slowQueryThresholdMs}ms), query errors, S3/UC extension
            failures, and Python kernel restarts will appear here with trace IDs.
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
                    <span
                      className={`rounded-md border px-2 py-0.5 font-mono text-[10px] font-semibold ${meta.badge}`}
                    >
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
  );
}
