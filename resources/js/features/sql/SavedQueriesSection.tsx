import { Bookmark, Trash2 } from 'lucide-react';
import { memo } from 'react';
import type { SavedQuery } from '../../types';

export interface SavedQueriesSectionProps {
  savedQueries: SavedQuery[];
  onOpen: (sq: SavedQuery) => void;
  onDelete: (id: number) => void;
}

function SavedQueriesSection({ savedQueries, onOpen, onDelete }: SavedQueriesSectionProps) {
  return (
    <>
      {savedQueries.map((sq) => (
        <div
          key={`sq-${sq.id}`}
          className="group flex items-center justify-between rounded-lg border border-transparent hover:border-indigo-500/30 hover:bg-indigo-500/10 px-2 py-1.5 transition"
        >
          <button
            type="button"
            onClick={() => onOpen(sq)}
            className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
          >
            <Bookmark className="h-3.5 w-3.5 shrink-0 text-indigo-400" />
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                {sq.name}
              </p>
              <p className="truncate font-mono text-[10px] text-slate-400">
                {sq.result_snapshot_json ? 'Query + Result' : 'Query'}
              </p>
            </div>
          </button>
          <button
            type="button"
            onClick={() => onDelete(sq.id)}
            className="rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      ))}
    </>
  );
}

export default memo(SavedQueriesSection);
