import {
  AlertTriangle,
  CheckCircle2,
  Loader2,
  Play,
  Plus,
  Save,
  ShieldCheck,
  XCircle,
} from 'lucide-react';
import { memo } from 'react';
import type { ContractsController } from './useContracts';

export interface ContractsViewProps {
  contracts: ContractsController;
}

function ContractsView({ contracts }: ContractsViewProps) {
  const {
    activeContract,
    name,
    setName,
    yamlSpec,
    setYamlSpec,
    runResult,
    runs,
    saving,
    running,
    error,
    saveContract,
    runContract,
    newContract,
  } = contracts;

  return (
    <div className="flex h-full flex-col overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-white/[0.02] px-4 py-2.5">
        <div className="flex items-center gap-2 min-w-0">
          <ShieldCheck className="h-4 w-4 text-cyan-500 dark:text-cyan-400 shrink-0" />
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Contract name (e.g. orders-daily)"
            className="rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 text-xs font-medium text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400 w-64"
          />
          {activeContract && (
            <span className="rounded-md bg-slate-200/70 dark:bg-white/10 px-1.5 py-0.5 font-mono text-[10px] text-slate-600 dark:text-slate-300">
              #{activeContract.id}
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={newContract}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-300 dark:border-white/10 px-2.5 py-1 text-xs font-medium text-slate-700 dark:text-slate-200 hover:border-cyan-400 cursor-pointer"
          >
            <Plus className="h-3.5 w-3.5" />
            New
          </button>
          <button
            type="button"
            onClick={() => void saveContract()}
            disabled={saving}
            className="inline-flex items-center gap-1 rounded-lg border border-cyan-500/40 bg-cyan-500/10 hover:bg-cyan-500/20 disabled:opacity-50 px-2.5 py-1 text-xs font-semibold text-cyan-700 dark:text-cyan-300 cursor-pointer"
          >
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            Save
          </button>
          <button
            type="button"
            onClick={() => void runContract()}
            disabled={running}
            className="inline-flex items-center gap-1 rounded-lg neon-cyan-btn disabled:opacity-50 px-3 py-1 text-xs font-semibold text-slate-950 cursor-pointer"
          >
            {running ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
            Run Checks
          </button>
        </div>
      </div>

      {error && (
        <div className="border-b border-rose-500/30 bg-rose-500/10 px-4 py-2 font-mono text-xs text-rose-700 dark:text-rose-300">
          {error}
        </div>
      )}

      <div className="grid flex-1 min-h-0 grid-cols-1 lg:grid-cols-2 divide-y lg:divide-y-0 lg:divide-x divide-slate-200 dark:divide-white/10">
        <div className="flex flex-col min-h-0 p-3 gap-2">
          <div className="flex items-center justify-between">
            <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
              ODCS v3 Contract YAML
            </span>
          </div>
          <textarea
            value={yamlSpec}
            onChange={(e) => setYamlSpec(e.target.value)}
            placeholder={`apiVersion: v3.0.1\nkind: DataContract\nname: orders-daily\nversion: 1.0.0\ndataset:\n  target:\n    kind: source\n    name: orders`}
            spellCheck={false}
            className="flex-1 min-h-[200px] w-full resize-none rounded-xl border border-slate-200 dark:border-white/10 bg-slate-950/95 p-3 font-mono text-xs text-cyan-100 focus:outline-none focus:border-cyan-400"
          />
        </div>

        <div className="flex flex-col min-h-0 overflow-y-auto p-3 gap-3">
          {runResult ? (
            <>
              <div
                className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2 text-xs ${
                  runResult.error_count > 0
                    ? 'border-rose-500/40 bg-rose-500/10 text-rose-700 dark:text-rose-200'
                    : runResult.warn_count > 0
                      ? 'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-200'
                      : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-200'
                }`}
              >
                <div className="flex items-center gap-2 font-semibold">
                  {runResult.error_count > 0 ? (
                    <XCircle className="h-4 w-4 text-rose-500" />
                  ) : runResult.warn_count > 0 ? (
                    <AlertTriangle className="h-4 w-4 text-amber-500" />
                  ) : (
                    <CheckCircle2 className="h-4 w-4 text-emerald-500" />
                  )}
                  <span>{runResult.drift_summary}</span>
                </div>
                <span className="font-mono text-[11px]">
                  {runResult.row_count.toLocaleString()} rows · {runResult.duration_ms}ms
                </span>
              </div>

              <div className="space-y-1.5">
                {runResult.checks.map((ch, idx) => (
                  <div
                    key={`${ch.name}-${idx}`}
                    className="flex items-start justify-between gap-3 rounded-lg border border-slate-200/80 dark:border-white/[0.07] bg-white/70 dark:bg-white/[0.02] px-3 py-2 text-xs"
                  >
                    <div className="flex items-start gap-2 min-w-0">
                      {ch.passed ? (
                        <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-500" />
                      ) : ch.severity === 'warn' ? (
                        <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
                      ) : (
                        <XCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-500" />
                      )}
                      <div className="min-w-0">
                        <p className="font-mono font-semibold text-slate-900 dark:text-white truncate">
                          {ch.name}
                        </p>
                        {ch.message && (
                          <p className="text-[11px] text-slate-600 dark:text-slate-300">
                            {ch.message}
                          </p>
                        )}
                      </div>
                    </div>
                    <span className="shrink-0 rounded bg-slate-100 dark:bg-white/10 px-1.5 py-0.5 font-mono text-[10px] text-slate-600 dark:text-slate-300">
                      {ch.check_type}
                    </span>
                  </div>
                ))}
              </div>
            </>
          ) : (
            <div className="flex flex-1 items-center justify-center rounded-xl border border-dashed border-slate-300 dark:border-white/10 p-6 text-center text-xs text-slate-500 dark:text-slate-400">
              Generate a contract from Summarize Profile or paste an ODCS v3 YAML spec, then click{' '}
              Run Checks to detect schema drift and data quality regressions.
            </div>
          )}

          {runs.length > 0 && (
            <div className="space-y-1.5 pt-2 border-t border-slate-200 dark:border-white/10">
              <p className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
                Recent Runs ({runs.length})
              </p>
              <div className="space-y-1">
                {runs.slice(0, 10).map((run) => (
                  <div
                    key={run.id}
                    className="flex items-center justify-between rounded-lg border border-slate-200/70 dark:border-white/[0.06] px-2.5 py-1.5 font-mono text-[11px]"
                  >
                    <span
                      className={
                        run.status === 'passed'
                          ? 'text-emerald-600 dark:text-emerald-400'
                          : run.status === 'warn'
                            ? 'text-amber-600 dark:text-amber-400'
                            : 'text-rose-600 dark:text-rose-400'
                      }
                    >
                      {run.status.toUpperCase()}
                    </span>
                    <span className="text-slate-500 dark:text-slate-400">
                      {run.row_count.toLocaleString()} rows · {run.error_count} err · {run.warn_count} warn · {run.duration_ms}ms
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

export default memo(ContractsView);
