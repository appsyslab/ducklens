import { useState, type FormEvent } from 'react';
import { Check, FolderKanban, Plus, Trash2, X } from 'lucide-react';
import { apiFetch } from '../lib/csrf';
import type { Workspace } from '../types';

interface WorkspacesModalProps {
  open: boolean;
  onClose: () => void;
  workspaces: Workspace[];
  activeWorkspace: Workspace;
  onSelect: (ws: Workspace) => void;
  onCreated: (ws: Workspace) => void;
  onDeleted: (id: number) => void;
}

export default function WorkspacesModal({
  open,
  onClose,
  workspaces,
  activeWorkspace,
  onSelect,
  onCreated,
  onDeleted,
}: WorkspacesModalProps) {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!open) return null;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);

    const res = await apiFetch<
      Workspace & { message?: string; errors?: Record<string, string | string[]> }
    >('/workspaces', {
      method: 'POST',
      body: JSON.stringify({
        name: name.trim(),
        description: description.trim(),
      }),
    });

    setSubmitting(false);

    if (!res.ok) {
      const firstErr = res.data.errors ? Object.values(res.data.errors)[0] : null;
      const msg = Array.isArray(firstErr)
        ? firstErr[0]
        : firstErr ?? res.data.message ?? 'Could not create workspace.';
      setError(msg);
      return;
    }

    onCreated(res.data);
    setName('');
    setDescription('');
  }

  async function removeWorkspace(id: number) {
    setError(null);
    const res = await apiFetch<{ error?: string }>(`/workspaces/${id}`, { method: 'DELETE' });
    if (!res.ok) {
      setError(res.data.error ?? 'Could not delete workspace.');
      return;
    }
    onDeleted(id);
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-xl rounded-2xl border border-slate-200 dark:border-cyan-500/20 glass-panel shadow-2xl max-h-[88vh] flex flex-col"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-slate-200 dark:border-white/10 px-5 py-4">
          <div className="flex items-center gap-2.5">
            <div className="h-8 w-8 rounded-lg bg-gradient-to-br from-indigo-500 to-cyan-500 flex items-center justify-center text-white shadow-lg shadow-indigo-500/25">
              <FolderKanban className="h-4 w-4" />
            </div>
            <div>
              <h2 className="font-display text-sm font-bold text-slate-900 dark:text-white">
                Projects &amp; Workspaces
              </h2>
              <p className="text-[11px] text-slate-500 dark:text-slate-400">
                Organize datasets, saved queries, result snapshots, and visualizations
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-white/10 hover:text-slate-200 cursor-pointer"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="overflow-auto p-5 space-y-6">
          <div className="space-y-2">
            <p className="font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
              Your Workspaces ({workspaces.length})
            </p>
            <div className="space-y-2">
              {workspaces.map((ws) => {
                const isActive = ws.id === activeWorkspace.id;
                return (
                  <div
                    key={ws.id}
                    className={`flex items-center justify-between rounded-xl border px-4 py-3 transition ${
                      isActive
                        ? 'border-cyan-500/50 bg-cyan-500/10'
                        : 'border-slate-200 dark:border-white/10 bg-white/50 dark:bg-black/25 hover:border-cyan-400/40'
                    }`}
                  >
                    <button
                      type="button"
                      onClick={() => onSelect(ws)}
                      className="flex-1 text-left cursor-pointer"
                    >
                      <div className="flex items-center gap-2">
                        <span className="font-display text-sm font-semibold text-slate-900 dark:text-white">
                          {ws.name}
                        </span>
                        {isActive && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-cyan-500/20 px-2 py-0.5 font-mono text-[10px] text-cyan-700 dark:text-cyan-300">
                            <Check className="h-3 w-3" /> Active
                          </span>
                        )}
                      </div>
                      {ws.description && (
                        <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                          {ws.description}
                        </p>
                      )}
                    </button>

                    {workspaces.length > 1 && (
                      <button
                        type="button"
                        onClick={() => void removeWorkspace(ws.id)}
                        title="Delete workspace"
                        className="ml-2 rounded-lg p-1.5 text-slate-400 hover:text-rose-400 hover:bg-rose-500/10 cursor-pointer"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                );
              })}
            </div>
          </div>

          <form onSubmit={submit} className="space-y-3 border-t border-slate-200 dark:border-white/10 pt-4">
            <p className="font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
              Create New Workspace
            </p>
            <div>
              <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                Project / Workspace Name
              </label>
              <input
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
                placeholder="Q1 Revenue Analysis"
                className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                Description (optional)
              </label>
              <input
                type="text"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="S3 parquet exports + Unity Catalog revenue rollups"
                className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
              />
            </div>

            {error && (
              <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-500 dark:text-rose-300">
                {error}
              </div>
            )}

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={submitting}
                className="inline-flex items-center gap-1.5 rounded-lg neon-cyan-btn disabled:opacity-50 px-4 py-2 text-xs font-semibold text-slate-950 cursor-pointer"
              >
                <Plus className="h-3.5 w-3.5" />
                {submitting ? 'Creating...' : 'Create & Switch'}
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  );
}
