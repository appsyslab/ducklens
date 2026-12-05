import { useState, type DragEvent, type FormEvent } from 'react';
import { Cloud, FileArchive, Folder, FolderOpen, Sparkles, Upload, X } from 'lucide-react';
import { apiFetch, getXsrfToken } from '../lib/csrf';
import type { DataSource, S3Profile } from '../types';

interface AddSourceModalProps {
  open: boolean;
  onClose: () => void;
  onCreated: (sources: DataSource[]) => void;
  s3Profiles: S3Profile[];
  workspaceId: number;
  demoPath: string;
}

export default function AddSourceModal({
  open,
  onClose,
  onCreated,
  s3Profiles,
  workspaceId,
  demoPath,
}: AddSourceModalProps) {
  const [mode, setMode] = useState<'local' | 's3' | 'zip'>('local');
  const [name, setName] = useState('');
  const [format, setFormat] = useState<'auto' | 'parquet' | 'csv' | 'delta' | 'iceberg'>('auto');
  const [path, setPath] = useState('');
  const [s3ProfileId, setS3ProfileId] = useState<string>('');
  const [delimiter, setDelimiter] = useState('');
  const [hivePartitioning, setHivePartitioning] = useState(false);
  const [unionByName, setUnionByName] = useState(false);
  const [ignoreErrors, setIgnoreErrors] = useState(false);
  const [zipFile, setZipFile] = useState<File | null>(null);
  const [dragging, setDragging] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [browsing, setBrowsing] = useState<'file' | 'folder' | null>(null);
  const [s3Files, setS3Files] = useState<string[]>([]);
  const [browsingS3, setBrowsingS3] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!open) return null;

  async function browseS3Prefix() {
    if (!path.trim()) {
      setError('Enter an S3 prefix like s3://my-bucket/folder/* to browse.');
      return;
    }
    setBrowsingS3(true);
    setError(null);
    const res = await apiFetch<{ files?: string[]; error?: string }>('/s3/browse', {
      method: 'POST',
      body: JSON.stringify({ prefix: path.trim() }),
    });
    setBrowsingS3(false);
    if (!res.ok || res.data.error) {
      setError(res.data.error ?? 'Could not browse S3 prefix.');
      setS3Files([]);
      return;
    }
    setS3Files(res.data.files ?? []);
  }

  function deriveAliasFromPath(filePath: string): string {
    const trimmed = filePath.trim().replace(/[\\/]+$/, '');
    const base = trimmed.split(/[\\/]/).pop() ?? '';
    const stem = base.replace(/\.(metadata\.json|parquet|csv\.gz|csv|tsv)$/i, '');
    let cleaned = stem.replace(/[^a-zA-Z0-9_]+/g, '_').replace(/^_+|_+$/g, '').toLowerCase();
    if (!cleaned) return '';
    if (/^[0-9]/.test(cleaned)) cleaned = `t_${cleaned}`;
    return cleaned.slice(0, 64);
  }

  async function openFinder(pickMode: 'file' | 'folder' = 'file') {
    setBrowsing(pickMode);
    setError(null);
    const res = await apiFetch<{ path?: string; cancelled?: boolean; error?: string }>(
      '/local-files/pick',
      {
        method: 'POST',
        body: JSON.stringify({ mode: pickMode }),
      },
    );
    setBrowsing(null);

    if (!res.ok) {
      setError(res.data.error ?? 'Could not open Finder.');
      return;
    }

    if (res.data.cancelled || !res.data.path) {
      return;
    }

    if (pickMode === 'folder') {
      setFormat('auto');
    }
    handlePathChange(res.data.path);
    if (!name.trim()) {
      const derived = deriveAliasFromPath(res.data.path);
      if (derived) setName(derived);
    }
  }

  function fillDemo() {
    setMode('local');
    setName('demo_sales');
    setFormat('csv');
    setPath(demoPath);
    setError(null);
  }

  function handlePathChange(val: string) {
    setPath(val);
    const lower = val.trim().toLowerCase();
    if (lower.startsWith('s3://')) {
      setMode('s3');
    }
    if (lower.endsWith('.csv') || lower.endsWith('.csv.gz') || lower.endsWith('.tsv')) {
      setFormat('csv');
    } else if (lower.endsWith('.parquet')) {
      setFormat('parquet');
    } else if (lower.endsWith('.metadata.json')) {
      setFormat('iceberg');
    }
  }

  function handleDrop(e: DragEvent<HTMLDivElement>) {
    e.preventDefault();
    setDragging(false);
    const dropped = e.dataTransfer.files?.[0];
    if (dropped) {
      setZipFile(dropped);
      setError(null);
    }
  }

  async function submitZip(e: FormEvent) {
    e.preventDefault();
    if (!zipFile) {
      setError('Please select a .zip archive to upload.');
      return;
    }

    setSubmitting(true);
    setError(null);

    const formData = new FormData();
    formData.append('file', zipFile);
    formData.append('workspace_id', String(workspaceId));

    const res = await fetch('/sources/upload-zip', {
      method: 'POST',
      headers: {
        Accept: 'application/json',
        'X-XSRF-TOKEN': getXsrfToken(),
      },
      credentials: 'same-origin',
      body: formData,
    });

    const data = (await res.json().catch(() => ({}))) as {
      sources?: DataSource[];
      error?: string;
      message?: string;
    };
    setSubmitting(false);

    if (!res.ok || !data.sources) {
      setError(data.error ?? data.message ?? 'Failed to upload ZIP archive.');
      return;
    }

    onCreated(data.sources);
    setZipFile(null);
    onClose();
  }

  async function submitPath(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);

    const payload: Record<string, unknown> = {
      workspace_id: workspaceId,
      name: name.trim(),
      path: path.trim(),
      source_type: mode === 's3' ? 's3' : 'local',
      format,
      s3_profile_id: s3ProfileId ? Number(s3ProfileId) : null,
      delimiter: delimiter || undefined,
      hive_partitioning: hivePartitioning,
      union_by_name: unionByName,
      ignore_errors: ignoreErrors,
    };

    const res = await apiFetch<
      DataSource & { message?: string; errors?: Record<string, string | string[]> }
    >('/sources', {
      method: 'POST',
      body: JSON.stringify(payload),
    });

    setSubmitting(false);

    if (!res.ok) {
      const firstFieldErr = res.data.errors ? Object.values(res.data.errors)[0] : null;
      const msg = Array.isArray(firstFieldErr)
        ? firstFieldErr[0]
        : firstFieldErr ?? res.data.message ?? 'Failed to add data source.';
      setError(msg);
      return;
    }

    onCreated([res.data]);
    setName('');
    setPath('');
    onClose();
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-lg rounded-2xl border border-slate-200 dark:border-cyan-500/20 glass-panel shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-slate-200 dark:border-white/10 px-5 py-4">
          <h2 className="font-display text-sm font-bold text-slate-900 dark:text-white">
            Load Data Source
          </h2>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={fillDemo}
              className="inline-flex items-center gap-1 rounded-lg border border-amber-500/35 bg-amber-500/10 px-2.5 py-1 text-xs font-medium text-amber-700 dark:text-amber-300 hover:bg-amber-500/20 cursor-pointer"
            >
              <Sparkles className="h-3.5 w-3.5" />
              Demo CSV
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg p-1 text-slate-400 hover:bg-white/10 hover:text-slate-200 cursor-pointer"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        <div className="p-5 space-y-4">
          <div className="grid grid-cols-3 gap-2">
            <button
              type="button"
              onClick={() => {
                setMode('local');
                setError(null);
              }}
              className={`flex items-center justify-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition cursor-pointer ${
                mode === 'local'
                  ? 'border-cyan-400 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300'
                  : 'border-slate-200 dark:border-white/10 text-slate-600 dark:text-slate-400 hover:bg-white/5'
              }`}
            >
              <FolderOpen className="h-3.5 w-3.5" />
              Local Path
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('zip');
                setError(null);
              }}
              className={`flex items-center justify-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition cursor-pointer ${
                mode === 'zip'
                  ? 'border-cyan-400 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300'
                  : 'border-slate-200 dark:border-white/10 text-slate-600 dark:text-slate-400 hover:bg-white/5'
              }`}
            >
              <FileArchive className="h-3.5 w-3.5" />
              Upload ZIP
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('s3');
                setError(null);
              }}
              className={`flex items-center justify-center gap-1.5 rounded-xl border px-3 py-2 text-xs font-medium transition cursor-pointer ${
                mode === 's3'
                  ? 'border-cyan-400 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300'
                  : 'border-slate-200 dark:border-white/10 text-slate-600 dark:text-slate-400 hover:bg-white/5'
              }`}
            >
              <Cloud className="h-3.5 w-3.5" />
              S3 / R2
            </button>
          </div>

          {mode === 'zip' ? (
            <form onSubmit={submitZip} className="space-y-4">
              <div
                onDragOver={(e) => {
                  e.preventDefault();
                  setDragging(true);
                }}
                onDragLeave={() => setDragging(false)}
                onDrop={handleDrop}
                className={`rounded-2xl border-2 border-dashed p-8 text-center transition ${
                  dragging
                    ? 'border-cyan-400 bg-cyan-500/10'
                    : 'border-slate-300 dark:border-white/15 bg-slate-50/50 dark:bg-black/25'
                }`}
              >
                <Upload className="h-8 w-8 mx-auto text-cyan-400 mb-3" />
                <p className="text-xs font-semibold text-slate-800 dark:text-white">
                  {zipFile ? zipFile.name : 'Drop a .zip archive here or click to choose'}
                </p>
                <p className="mt-1 text-[11px] text-slate-500 dark:text-slate-400">
                  Automatically extracts Delta Lake &amp; Apache Iceberg tables as well as{' '}
                  <code className="text-cyan-400">.csv</code>,{' '}
                  <code className="text-cyan-400">.tsv</code>, and{' '}
                  <code className="text-cyan-400">.parquet</code> files into this workspace (max 128 MB).
                </p>
                <label className="mt-4 inline-flex items-center gap-1.5 rounded-xl border border-cyan-500/40 bg-cyan-500/10 hover:bg-cyan-500/20 px-3.5 py-2 text-xs font-semibold text-cyan-700 dark:text-cyan-300 cursor-pointer">
                  <FileArchive className="h-3.5 w-3.5" />
                  Choose .zip File
                  <input
                    type="file"
                    accept=".zip,application/zip"
                    className="hidden"
                    onChange={(e) => {
                      setZipFile(e.target.files?.[0] ?? null);
                      setError(null);
                    }}
                  />
                </label>
              </div>

              {error && (
                <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-500 dark:text-rose-300">
                  {error}
                </div>
              )}

              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={onClose}
                  className="rounded-lg border border-slate-300 dark:border-white/10 px-3.5 py-2 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-white/10 cursor-pointer"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={submitting || !zipFile}
                  className="rounded-lg neon-cyan-btn disabled:opacity-50 px-4 py-2 text-xs font-semibold text-slate-950 cursor-pointer"
                >
                  {submitting ? 'Extracting...' : 'Upload & Extract ZIP'}
                </button>
              </div>
            </form>
          ) : (
            <form onSubmit={submitPath} className="space-y-4">
              <div className="grid grid-cols-3 gap-3">
                <div className="col-span-2">
                  <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                    View Name (SQL alias)
                  </label>
                  <input
                    type="text"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    required
                    placeholder="orders"
                    className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                    Format
                  </label>
                  <select
                    value={format}
                    onChange={(e) =>
                      setFormat(e.target.value as 'auto' | 'parquet' | 'csv' | 'delta' | 'iceberg')
                    }
                    className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 text-xs text-slate-900 dark:text-white"
                  >
                    <option value="auto">Auto-detect</option>
                    <option value="parquet">Parquet</option>
                    <option value="csv">CSV / TSV</option>
                    <option value="delta">Delta Lake</option>
                    <option value="iceberg">Apache Iceberg</option>
                  </select>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                  {mode === 's3' ? 'S3 URI (supports globs)' : 'Local File, Folder, or Glob Path'}
                </label>
                <div className="flex gap-2">
                  <input
                    type="text"
                    value={path}
                    onChange={(e) => handlePathChange(e.target.value)}
                    required
                    placeholder={
                      mode === 's3'
                        ? 's3://my-bucket/events/2026/*.parquet'
                        : '/Users/you/data/sales.parquet or /Users/you/tables/orders_delta'
                    }
                    className="flex-1 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 font-mono text-xs text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
                  />
                  {mode === 'local' && (
                    <>
                      <button
                        type="button"
                        onClick={() => void openFinder('file')}
                        disabled={browsing !== null}
                        className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-cyan-500/35 bg-cyan-500/10 hover:bg-cyan-500/20 disabled:opacity-50 px-2.5 py-2 text-xs font-medium text-cyan-700 dark:text-cyan-300 transition cursor-pointer"
                      >
                        <FolderOpen className="h-3.5 w-3.5" />
                        {browsing === 'file' ? 'Opening...' : 'Browse Finder'}
                      </button>
                      <button
                        type="button"
                        onClick={() => void openFinder('folder')}
                        disabled={browsing !== null}
                        title="Pick a local Delta Lake, Apache Iceberg, or data directory"
                        className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-amber-500/35 bg-amber-500/10 hover:bg-amber-500/20 disabled:opacity-50 px-2.5 py-2 text-xs font-medium text-amber-700 dark:text-amber-300 transition cursor-pointer"
                      >
                        <Folder className="h-3.5 w-3.5" />
                        {browsing === 'folder' ? 'Opening...' : 'Pick Folder'}
                      </button>
                    </>
                  )}
                  {mode === 's3' && (
                    <button
                      type="button"
                      onClick={() => void browseS3Prefix()}
                      disabled={browsingS3}
                      className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-cyan-500/35 bg-cyan-500/10 hover:bg-cyan-500/20 disabled:opacity-50 px-3 py-2 text-xs font-medium text-cyan-700 dark:text-cyan-300 transition cursor-pointer"
                    >
                      <Cloud className="h-3.5 w-3.5" />
                      {browsingS3 ? 'Listing...' : 'Browse S3'}
                    </button>
                  )}
                </div>
                {mode === 's3' && s3Files.length > 0 && (
                  <div className="mt-2 max-h-36 overflow-auto rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/70 dark:bg-black/40 p-1.5 space-y-0.5">
                    {s3Files.map((f) => (
                      <button
                        key={f}
                        type="button"
                        onClick={() => {
                          handlePathChange(f);
                          if (!name.trim()) {
                            const d = deriveAliasFromPath(f);
                            if (d) setName(d);
                          }
                        }}
                        className="w-full truncate rounded-md px-2 py-1 text-left font-mono text-[11px] text-slate-700 dark:text-cyan-200 hover:bg-cyan-500/15 cursor-pointer"
                      >
                        {f}
                      </button>
                    ))}
                  </div>
                )}
              </div>

              {mode === 's3' && (
                <div>
                  <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                    S3 Credential Profile (optional)
                  </label>
                  <select
                    value={s3ProfileId}
                    onChange={(e) => setS3ProfileId(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3 py-2 text-xs text-slate-900 dark:text-white"
                  >
                    <option value="">Default / Active S3 Secrets</option>
                    {s3Profiles.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} ({p.auth_type} · {p.region})
                      </option>
                    ))}
                  </select>
                </div>
              )}

              {format !== 'delta' && format !== 'iceberg' && (
                <div className="rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/50 dark:bg-black/25 p-3 space-y-2.5">
                  <p className="font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                    Reader Options
                  </p>
                  <div className="flex flex-wrap gap-4 text-xs text-slate-700 dark:text-slate-300">
                    <label className="flex items-center gap-1.5 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={hivePartitioning}
                        onChange={(e) => setHivePartitioning(e.target.checked)}
                      />
                      Hive partitioning
                    </label>
                    <label className="flex items-center gap-1.5 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={unionByName}
                        onChange={(e) => setUnionByName(e.target.checked)}
                      />
                      Union by name
                    </label>
                    {format === 'csv' && (
                      <label className="flex items-center gap-1.5 cursor-pointer">
                        <input
                          type="checkbox"
                          checked={ignoreErrors}
                          onChange={(e) => setIgnoreErrors(e.target.checked)}
                        />
                        Ignore CSV errors
                      </label>
                    )}
                  </div>
                  {format === 'csv' && (
                    <div className="flex items-center gap-2 pt-1">
                      <label className="text-xs text-slate-600 dark:text-slate-400">
                        Delimiter (auto if blank):
                      </label>
                      <input
                        type="text"
                        value={delimiter}
                        onChange={(e) => setDelimiter(e.target.value)}
                        maxLength={2}
                        placeholder=","
                        className="w-16 rounded border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2 py-1 font-mono text-xs"
                      />
                    </div>
                  )}
                </div>
              )}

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
                  className="rounded-lg neon-cyan-btn disabled:opacity-50 px-4 py-2 text-xs font-semibold text-slate-950 cursor-pointer"
                >
                  {submitting ? 'Mounting...' : 'Mount Source'}
                </button>
              </div>
            </form>
          )}
        </div>
      </div>
    </div>
  );
}
