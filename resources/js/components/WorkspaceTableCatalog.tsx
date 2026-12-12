import {
  ChevronDown,
  ChevronRight,
  Database,
  Eye,
  RefreshCw,
  Table2,
  Trash2,
} from 'lucide-react';
import { useState } from 'react';
import type { WorkspaceTableInfo } from '../types';

interface WorkspaceTableCatalogProps {
  tables: WorkspaceTableInfo[];
  loading: boolean;
  storageMode: string;
  selectedKey: string | null;
  onRefresh: () => void;
  onSample: (table: WorkspaceTableInfo) => void;
  onSummarize: (table: WorkspaceTableInfo) => void;
  onInsertSelect: (table: WorkspaceTableInfo) => void;
  onDrop: (table: WorkspaceTableInfo) => void;
}

export default function WorkspaceTableCatalog({
  tables,
  loading,
  storageMode,
  selectedKey,
  onRefresh,
  onSample,
  onSummarize,
  onInsertSelect,
  onDrop,
}: WorkspaceTableCatalogProps) {
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  function toggleExpanded(key: string) {
    setExpanded((prev) => ({ ...prev, [key]: !prev[key] }));
  }

  return (
    <div className="p-3">
      <div className="flex items-center justify-between mb-2.5">
        <div className="flex items-center gap-1.5 min-w-0">
          <Database className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400 shrink-0" />
          <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-emerald-600 dark:text-emerald-400 truncate">
            Workspace Tables ({tables.length})
          </span>
        </div>
        <button
          type="button"
          onClick={onRefresh}
          disabled={loading}
          title="Refresh workspace tables"
          className="rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] p-1 text-slate-500 dark:text-slate-400 hover:border-emerald-400 hover:text-emerald-600 dark:hover:text-emerald-300 disabled:opacity-40 cursor-pointer"
        >
          <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin text-emerald-400' : ''}`} />
        </button>
      </div>

      {storageMode === 'memory' ? (
        <div className="rounded-xl border border-dashed border-slate-300 dark:border-white/15 bg-slate-50/50 dark:bg-white/[0.02] p-3 text-center">
          <p className="text-[11px] text-slate-500 dark:text-slate-400">
            Memory mode does not save tables across sessions. Use local storage to keep tables.
          </p>
        </div>
      ) : tables.length === 0 ? (
        <div className="rounded-xl border border-dashed border-emerald-500/25 bg-emerald-500/[0.03] p-3 text-center">
          <p className="text-[11px] text-slate-500 dark:text-slate-400">
            No saved tables yet. Run <code className="text-emerald-500 dark:text-emerald-400">CREATE TABLE</code> or{' '}
            <code className="text-emerald-500 dark:text-emerald-400">CREATE VIEW</code> to store data here.
          </p>
        </div>
      ) : (
        <div className="space-y-1.5">
          {tables.map((tbl) => {
            const key = `${tbl.schema}.${tbl.name}`;
            const isOpen = !!expanded[key];
            const isSelected = selectedKey === key;
            const displayName = tbl.schema === 'main' ? tbl.name : key;

            return (
              <div
                key={key}
                className={`group rounded-xl border px-2.5 py-2 transition ${
                  isSelected
                    ? 'border-emerald-500/50 bg-emerald-500/10 shadow-[0_0_16px_rgba(16,185,129,0.12)]'
                    : 'border-slate-200/70 dark:border-white/[0.06] bg-white/40 dark:bg-black/20 hover:border-emerald-500/35'
                }`}
              >
                <div className="flex items-center justify-between gap-1.5">
                  <button
                    type="button"
                    onClick={() => toggleExpanded(key)}
                    className="flex min-w-0 flex-1 items-center gap-1.5 text-left cursor-pointer"
                    title="Show or hide columns"
                  >
                    {isOpen ? (
                      <ChevronDown className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                    ) : (
                      <ChevronRight className="h-3.5 w-3.5 text-slate-400 shrink-0" />
                    )}
                    {tbl.type === 'VIEW' ? (
                      <Eye className="h-3.5 w-3.5 text-indigo-400 shrink-0" />
                    ) : (
                      <Table2 className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400 shrink-0" />
                    )}
                    <span
                      className="truncate font-mono text-xs font-semibold text-slate-900 dark:text-white"
                      title={displayName}
                    >
                      {displayName}
                    </span>
                  </button>

                  <span
                    className={`rounded px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase shrink-0 ${
                      tbl.type === 'VIEW'
                        ? 'bg-indigo-500/15 text-indigo-600 dark:text-indigo-300'
                        : 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                    }`}
                  >
                    {tbl.type}
                  </span>
                </div>

                <div className="mt-1 flex items-center gap-2 pl-5 font-mono text-[10px] text-slate-400">
                  <span>{tbl.columns.length} cols</span>
                  {typeof tbl.row_count === 'number' && (
                    <span>· ~{tbl.row_count.toLocaleString()} rows</span>
                  )}
                </div>

                {isOpen && tbl.columns.length > 0 && (
                  <div className="mt-2 ml-3 rounded-lg border border-slate-200/70 dark:border-white/[0.06] bg-slate-50/70 dark:bg-black/30 px-2 py-1.5 space-y-1 max-h-36 overflow-auto">
                    {tbl.columns.map((col) => (
                      <div
                        key={col.name}
                        className="flex items-center justify-between gap-2 font-mono text-[10px]"
                      >
                        <span className="truncate text-slate-700 dark:text-slate-200">
                          {col.name}
                        </span>
                        <span className="shrink-0 text-[9px] text-slate-400 uppercase">
                          {col.type}
                        </span>
                      </div>
                    ))}
                  </div>
                )}

                <div className="mt-2 flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => onSample(tbl)}
                    className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-600 dark:hover:text-cyan-300 cursor-pointer"
                  >
                    Sample
                  </button>
                  <button
                    type="button"
                    onClick={() => onSummarize(tbl)}
                    className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-amber-400 hover:text-amber-600 dark:hover:text-amber-300 cursor-pointer"
                  >
                    Summarize
                  </button>
                  <button
                    type="button"
                    onClick={() => onInsertSelect(tbl)}
                    className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-emerald-400 cursor-pointer"
                  >
                    SQL
                  </button>
                  <button
                    type="button"
                    onClick={() => onDrop(tbl)}
                    title={`Drop ${tbl.type.toLowerCase()} ${displayName}`}
                    className="ml-auto rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 transition cursor-pointer"
                  >
                    <Trash2 className="h-3 w-3" />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
