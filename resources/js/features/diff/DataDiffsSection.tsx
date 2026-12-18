import { GitCompareArrows, Trash2 } from 'lucide-react';
import { memo } from 'react';
import type { DataDiff } from '../../types';

export interface DataDiffsSectionProps {
  dataDiffs: DataDiff[];
  onOpen: (diff: DataDiff) => void;
  onDelete: (id: number) => void;
}

function DataDiffsSection({ dataDiffs, onOpen, onDelete }: DataDiffsSectionProps) {
  return (
    <>
      {dataDiffs.map((diff) => (
        <div
          key={`diff-${diff.id}`}
          className="group flex items-center justify-between rounded-lg border border-transparent hover:border-indigo-500/30 hover:bg-indigo-500/10 px-2 py-1.5 transition"
        >
          <button
            type="button"
            onClick={() => onOpen(diff)}
            className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
          >
            <GitCompareArrows className="h-3.5 w-3.5 shrink-0 text-emerald-500 dark:text-emerald-400" />
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                {diff.name}
              </p>
              <p className="truncate font-mono text-[10px] text-slate-400">
                Diff · {diff.sample_pct}%
              </p>
            </div>
          </button>
          <button
            type="button"
            onClick={() => onDelete(diff.id)}
            aria-label={`Delete ${diff.name}`}
            className="rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      ))}
    </>
  );
}

export default memo(DataDiffsSection);
