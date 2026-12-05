import { useState, type FormEvent } from 'react';
import { Layers, ShieldCheck, Trash2, X } from 'lucide-react';
import { apiFetch } from '../lib/csrf';
import type { UCConnection } from '../types';

interface UCConnectionsModalProps {
  open: boolean;
  onClose: () => void;
  connections: UCConnection[];
  onCreated: (conn: UCConnection) => void;
  onDeleted: (id: number) => void;
}

export default function UCConnectionsModal({
  open,
  onClose,
  connections,
  onCreated,
  onDeleted,
}: UCConnectionsModalProps) {
  const [name, setName] = useState('');
  const [endpoint, setEndpoint] = useState('');
  const [catalogName, setCatalogName] = useState('');
  const [defaultSchema, setDefaultSchema] = useState('default');
  const [awsRegion, setAwsRegion] = useState('us-east-1');
  const [token, setToken] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!open) return null;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);

    const res = await apiFetch<
      UCConnection & { message?: string; errors?: Record<string, string | string[]> }
    >('/uc-connections', {
      method: 'POST',
      body: JSON.stringify({
        name: name.trim(),
        endpoint: endpoint.trim(),
        catalog_name: catalogName.trim(),
        default_schema: defaultSchema.trim() || 'default',
        aws_region: awsRegion.trim(),
        token: token.trim(),
      }),
    });

    setSubmitting(false);

    if (!res.ok) {
      const firstErr = res.data.errors ? Object.values(res.data.errors)[0] : null;
      const msg = Array.isArray(firstErr)
        ? firstErr[0]
        : firstErr ?? res.data.message ?? 'Failed to add Unity Catalog connection.';
      setError(msg);
      return;
    }

    onCreated(res.data);
    setName('');
    setEndpoint('');
    setCatalogName('');
    setToken('');
  }

  async function removeConnection(id: number) {
    const res = await apiFetch(`/uc-connections/${id}`, { method: 'DELETE' });
    if (res.ok) {
      onDeleted(id);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-2xl rounded-2xl border border-slate-200 dark:border-cyan-500/20 glass-panel shadow-2xl max-h-[90vh] flex flex-col"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-slate-200 dark:border-white/10 px-5 py-4">
          <div className="flex items-center gap-2.5">
            <div className="h-8 w-8 rounded-lg bg-gradient-to-br from-orange-500 to-rose-600 flex items-center justify-center text-white shadow-lg shadow-orange-500/20">
              <Layers className="h-4 w-4" />
            </div>
            <div>
              <h2 className="font-display text-sm font-bold text-slate-900 dark:text-white">
                Databricks Unity Catalog
              </h2>
              <p className="text-[11px] text-slate-500 dark:text-slate-400">
                Attach remote UC Delta catalogs via DuckDB <code className="text-cyan-500">unity_catalog</code> &amp; <code className="text-cyan-500">delta</code>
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
          {connections.length > 0 && (
            <div className="space-y-2">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                Attached Catalogs
              </p>
              <div className="divide-y divide-slate-200 dark:divide-white/10 rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/50 dark:bg-black/25">
                {connections.map((c) => (
                  <div key={c.id} className="flex items-center justify-between px-4 py-3 text-xs">
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="font-mono font-semibold text-slate-900 dark:text-white">
                          {c.name}
                        </span>
                        <span className="rounded-md bg-orange-500/15 border border-orange-500/30 px-1.5 py-0.5 font-mono text-[10px] text-orange-600 dark:text-orange-300">
                          {c.catalog_name}
                        </span>
                        {c.aws_region && (
                          <span className="font-mono text-[10px] text-slate-400">
                            {c.aws_region}
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 truncate font-mono text-[11px] text-slate-500 dark:text-slate-400">
                        {c.endpoint}
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => void removeConnection(c.id)}
                      className="rounded-lg p-1.5 text-slate-400 hover:text-rose-400 hover:bg-rose-500/10 cursor-pointer"
                      title="Disconnect catalog"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          )}

          <form onSubmit={submit} className="space-y-4">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
              Attach New Unity Catalog
            </p>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                  Local DuckDB Alias
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                  placeholder="prod_uc"
                  className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                  UC Catalog Name
                </label>
                <input
                  type="text"
                  value={catalogName}
                  onChange={(e) => setCatalogName(e.target.value)}
                  required
                  placeholder="main"
                  className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
                />
              </div>
            </div>

            <div>
              <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                Databricks Workspace / UC Endpoint URL
              </label>
              <input
                type="url"
                value={endpoint}
                onChange={(e) => setEndpoint(e.target.value)}
                required
                placeholder="https://dbc-12345678-abcd.cloud.databricks.com"
                className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                  Default Schema
                </label>
                <input
                  type="text"
                  value={defaultSchema}
                  onChange={(e) => setDefaultSchema(e.target.value)}
                  placeholder="default"
                  className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                  AWS Region (optional)
                </label>
                <input
                  type="text"
                  value={awsRegion}
                  onChange={(e) => setAwsRegion(e.target.value)}
                  placeholder="us-east-1"
                  className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
                />
              </div>
            </div>

            <div className="rounded-xl border border-cyan-500/20 bg-cyan-500/5 p-3.5 space-y-2">
              <div className="flex items-center gap-1.5 text-[11px] font-medium text-cyan-600 dark:text-cyan-300">
                <ShieldCheck className="h-3.5 w-3.5" />
                Databricks Personal Access Token / OAuth Token (AES-256 encrypted at rest)
              </div>
              <input
                type="password"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                required
                placeholder="dapi..."
                className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/50 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
              />
            </div>

            {error && (
              <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-500 dark:text-rose-300">
                {error}
              </div>
            )}

            <div className="flex justify-end gap-2 pt-1">
              <button
                type="button"
                onClick={onClose}
                className="rounded-lg border border-slate-300 dark:border-white/10 px-3.5 py-2 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-white/10 cursor-pointer"
              >
                Cancel
              </button>
              <button
                type="submit"
                disabled={submitting}
                className="rounded-lg neon-cyan-btn disabled:opacity-50 px-4 py-2 text-xs font-semibold text-slate-950 transition cursor-pointer"
              >
                {submitting ? 'Attaching...' : 'Attach Unity Catalog'}
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  );
}
