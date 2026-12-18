import { History } from 'lucide-react';
import { memo } from 'react';
import type { QueryHistoryItem } from '../../types';

export interface QueryLogSectionProps {
  history: QueryHistoryItem[];
  onSelectSql: (sql: string) => void;
}

function QueryLogSection({ history, onSelectSql }: QueryLogSectionProps) {
  return (
    <div className="border-t border-slate-200/80 dark:border-white/[0.08] h-36 flex flex-col shrink-0">
      <div className="flex items-center gap-1.5 px-3.5 py-2 border-b border-slate-200/70 dark:border-white/[0.06]">
        <History className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
        <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
          Query Log
        </span>
      </div>
      <div className="flex-1 overflow-auto p-1.5 space-y-1">
        {history.length === 0 ? (
          <p className="px-2 py-4 text-center text-[11px] text-slate-400">
            No executions in this workspace.
          </p>
        ) : (
          history.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => onSelectSql(item.sql)}
              className="w-full rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 dark:hover:bg-white/[0.05] transition cursor-pointer"
            >
              <div className="flex items-center gap-1.5">
                <span
                  className={`h-1.5 w-1.5 rounded-full shrink-0 ${
                    item.status === 'ok'
                      ? 'bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.8)]'
                      : 'bg-rose-500 shadow-[0_0_6px_rgba(244,63,94,0.8)]'
                  }`}
                />
                <span className="truncate font-mono text-[11px] text-slate-800 dark:text-slate-200">
                  {item.sql.replace(/\s+/g, ' ')}
                </span>
              </div>
              <div className="mt-0.5 pl-3 font-mono text-[10px] text-slate-400">
                {item.status === 'ok'
                  ? `${item.row_count} rows · ${item.duration_ms}ms`
                  : 'Execution Error'}
              </div>
            </button>
          ))
        )}
      </div>
    </div>
  );
}

export default memo(QueryLogSection);
