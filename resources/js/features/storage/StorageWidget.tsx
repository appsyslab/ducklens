import { HardDrive, Loader2, RefreshCw, RotateCcw } from 'lucide-react';
import { memo } from 'react';
import type { CloudContext, StorageStats } from '../../types';
import { formatStorageBytes } from './useWorkspaceStorage';

export interface StorageWidgetProps {
  storageStats: StorageStats | null | undefined;
  compacting: boolean;
  resetting: boolean;
  notice: string | null;
  cloud?: CloudContext;
  onCompact: () => void;
  onReset: () => void;
}

function StorageWidget({
  storageStats,
  compacting,
  resetting,
  notice,
  cloud,
  onCompact,
  onReset,
}: StorageWidgetProps) {
  if (!storageStats) return null;

  const pct =
    storageStats.quota_bytes > 0
      ? Math.min(100, Math.round((storageStats.used_bytes / storageStats.quota_bytes) * 100))
      : 0;
  const barColor =
    pct >= 85 ? 'bg-rose-500' : pct >= 65 ? 'bg-amber-400' : 'bg-cyan-400';

  return (
    <div className="border-t border-slate-200/80 dark:border-white/[0.08] px-3 py-2.5 shrink-0 space-y-2">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 min-w-0">
          <HardDrive className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400 shrink-0" />
          <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400 truncate">
            Workspace Storage
          </span>
        </div>
        <span
          className={`rounded px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase ${
            storageStats.mode === 'ducklake'
              ? 'bg-indigo-500/15 text-indigo-600 dark:text-indigo-300'
              : storageStats.mode === 'memory'
                ? 'bg-slate-500/15 text-slate-600 dark:text-slate-300'
                : 'bg-cyan-500/15 text-cyan-700 dark:text-cyan-300'
          }`}
        >
          {storageStats.mode}
        </span>
      </div>

      {storageStats.mode === 'local' ? (
        <>
          <div className="space-y-1">
            <div className="flex items-center justify-between font-mono text-[10px] text-slate-600 dark:text-slate-300">
              <span>{formatStorageBytes(storageStats.used_bytes)}</span>
              <span className="text-slate-400">
                {storageStats.quota_bytes > 0
                  ? `/ ${formatStorageBytes(storageStats.quota_bytes)} (${pct}%)`
                  : 'No quota'}
              </span>
            </div>
            {storageStats.quota_bytes > 0 && (
              <div className="h-1.5 w-full rounded-full bg-slate-200 dark:bg-white/10 overflow-hidden">
                <div
                  className={`h-full rounded-full transition-all ${barColor}`}
                  style={{ width: `${Math.max(pct, storageStats.used_bytes > 0 ? 3 : 0)}%` }}
                />
              </div>
            )}
            {storageStats.free_disk_bytes > 0 && (
              <p className="font-mono text-[9px] text-slate-400">
                Volume free: {formatStorageBytes(storageStats.free_disk_bytes)}
              </p>
            )}
          </div>

          <div className="flex items-center gap-1.5">
            <button
              type="button"
              disabled={compacting || resetting}
              onClick={onCompact}
              title="Run CHECKPOINT & VACUUM to reclaim unused space"
              className="flex-1 inline-flex items-center justify-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-1 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-600 dark:hover:text-cyan-300 disabled:opacity-50 cursor-pointer"
            >
              {compacting ? (
                <Loader2 className="h-3 w-3 animate-spin" />
              ) : (
                <RefreshCw className="h-3 w-3" />
              )}
              Compact
            </button>
            <button
              type="button"
              disabled={compacting || resetting}
              onClick={onReset}
              title="Remove persistent workspace .duckdb file"
              className="flex-1 inline-flex items-center justify-center gap-1 rounded-lg border border-rose-500/25 bg-rose-500/5 px-2 py-1 text-[10px] font-medium text-rose-600 dark:text-rose-400 hover:bg-rose-500/15 disabled:opacity-50 cursor-pointer"
            >
              {resetting ? (
                <Loader2 className="h-3 w-3 animate-spin" />
              ) : (
                <RotateCcw className="h-3 w-3" />
              )}
              Reset DB
            </button>
          </div>
        </>
      ) : storageStats.mode === 'ducklake' ? (
        <div className="space-y-0.5">
          <p
            className="truncate font-mono text-[10px] text-slate-600 dark:text-slate-300"
            title={storageStats.location}
          >
            {storageStats.location}
          </p>
          <p className="font-mono text-[9px] text-slate-400">
            Parquet in object storage · spill-only container
          </p>
        </div>
      ) : (
        <p className="font-mono text-[10px] text-slate-400">
          In-memory only · ephemeral session storage
        </p>
      )}

      {notice && (
        <p className="font-mono text-[10px] text-emerald-600 dark:text-emerald-400">{notice}</p>
      )}
      {cloud?.storage_banner && (
        <p className="rounded-lg border border-indigo-500/20 bg-indigo-500/5 px-2 py-1 font-mono text-[10px] text-indigo-700 dark:text-indigo-300">
          {cloud.storage_banner}
        </p>
      )}
    </div>
  );
}

export default memo(StorageWidget);
