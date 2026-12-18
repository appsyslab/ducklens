import { BookOpen, Trash2 } from 'lucide-react';
import { memo } from 'react';
import type { Notebook } from '../../types';

export interface NotebooksSectionProps {
  notebooks: Notebook[];
  activeNotebookId: number | null;
  isNotebooksTabActive: boolean;
  onOpen: (nb: Notebook) => void;
  onDelete: (id: number) => void;
}

function NotebooksSection({
  notebooks,
  activeNotebookId,
  isNotebooksTabActive,
  onOpen,
  onDelete,
}: NotebooksSectionProps) {
  return (
    <>
      {notebooks.map((nb) => (
        <div
          key={`nb-${nb.id}`}
          className={`group flex items-center justify-between rounded-lg border px-2 py-1.5 transition ${
            isNotebooksTabActive && activeNotebookId === nb.id
              ? 'border-cyan-500/40 bg-cyan-500/10'
              : 'border-transparent hover:border-cyan-500/30 hover:bg-cyan-500/10'
          }`}
        >
          <button
            type="button"
            onClick={() => onOpen(nb)}
            className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
          >
            <BookOpen className="h-3.5 w-3.5 shrink-0 text-cyan-400" />
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                {nb.name}
              </p>
              <p className="truncate font-mono text-[10px] text-slate-400">
                Jupyter Notebook (.ipynb)
              </p>
            </div>
          </button>
          <button
            type="button"
            onClick={() => onDelete(nb.id)}
            className="rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      ))}
    </>
  );
}

export default memo(NotebooksSection);
