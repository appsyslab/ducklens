import {
  ArrowDown,
  ArrowUp,
  BookOpen,
  Code2,
  Database,
  Download,
  Eye,
  FileText,
  Loader2,
  Pencil,
  Play,
  Plus,
  RotateCcw,
  Save,
  Trash2,
  Upload,
} from 'lucide-react';
import { useEffect, useRef, useState, type ChangeEvent, type KeyboardEvent, type ReactNode } from 'react';
import { apiFetch } from '../lib/csrf';
import type { Notebook, NotebookCell, QueryResult } from '../types';
import DataGrid from './DataGrid';

interface NotebookViewProps {
  workspaceId: number;
  activeNotebook: Notebook | null;
  onSaved: (nb: Notebook, isNew: boolean) => void;
  onNew: () => void;
}

function makeCell(type: NotebookCell['type'], source = ''): NotebookCell {
  return {
    id: `cell_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
    type,
    source,
  };
}

function defaultCells(): NotebookCell[] {
  return [
    makeCell('markdown', '# Analysis Notebook\nExplore datasets with DuckDB SQL and Python cells, then export to `.ipynb`.'),
    makeCell('sql', `SELECT 'Notebook Ready' AS status, version() AS duckdb_version;`),
    makeCell('python', `print("Hello from Python inside DuckDB Query!")`),
  ];
}

function parseCells(raw: string): NotebookCell[] {
  try {
    const parsed = JSON.parse(raw) as NotebookCell[];
    if (Array.isArray(parsed) && parsed.length > 0) return parsed;
  } catch {
    // fallback
  }
  return defaultCells();
}

function renderInlineMarkdown(text: string): ReactNode[] {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*|\*[^*]+\*)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code
          key={idx}
          className="rounded bg-cyan-500/15 border border-cyan-500/20 px-1 py-0.5 font-mono text-[11px] text-cyan-700 dark:text-cyan-300"
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return (
        <strong key={idx} className="font-semibold text-slate-900 dark:text-white">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith('*') && part.endsWith('*') && part.length > 2) {
      return (
        <em key={idx} className="italic">
          {part.slice(1, -1)}
        </em>
      );
    }
    return part;
  });
}

function renderMarkdownLines(src: string) {
  return src.split('\n').map((line, i) => {
    if (line.startsWith('### ')) {
      return (
        <h3 key={i} className="font-display text-sm font-bold text-slate-900 dark:text-white mt-2">
          {renderInlineMarkdown(line.slice(4))}
        </h3>
      );
    }
    if (line.startsWith('## ')) {
      return (
        <h2 key={i} className="font-display text-base font-bold text-slate-900 dark:text-white mt-2">
          {renderInlineMarkdown(line.slice(3))}
        </h2>
      );
    }
    if (line.startsWith('# ')) {
      return (
        <h1 key={i} className="font-display text-lg font-bold text-slate-900 dark:text-white">
          {renderInlineMarkdown(line.slice(2))}
        </h1>
      );
    }
    if (line.startsWith('> ')) {
      return (
        <blockquote
          key={i}
          className="border-l-2 border-indigo-400 pl-3 text-xs italic text-slate-600 dark:text-slate-300"
        >
          {renderInlineMarkdown(line.slice(2))}
        </blockquote>
      );
    }
    if (line.startsWith('- ') || line.startsWith('* ')) {
      return (
        <li key={i} className="ml-4 list-disc text-xs text-slate-700 dark:text-slate-300">
          {renderInlineMarkdown(line.slice(2))}
        </li>
      );
    }
    if (line.trim() === '') {
      return <div key={i} className="h-2" />;
    }
    return (
      <p key={i} className="text-xs leading-relaxed text-slate-700 dark:text-slate-300">
        {renderInlineMarkdown(line)}
      </p>
    );
  });
}

export default function NotebookView({
  workspaceId,
  activeNotebook,
  onSaved,
  onNew,
}: NotebookViewProps) {
  const [name, setName] = useState(activeNotebook?.name ?? 'Untitled Notebook');
  const [cells, setCells] = useState<NotebookCell[]>(
    activeNotebook ? parseCells(activeNotebook.cells_json) : defaultCells(),
  );
  const [previewMd, setPreviewMd] = useState<Record<string, boolean>>({});
  const [runningCellId, setRunningCellId] = useState<string | null>(null);
  const [runningAll, setRunningAll] = useState(false);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const execCounterRef = useRef(1);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  useEffect(() => {
    if (activeNotebook) {
      setName(activeNotebook.name);
      setCells(parseCells(activeNotebook.cells_json));
      setDirty(false);
      setStatusMsg(null);
    } else {
      setName('Untitled Notebook');
      setCells(defaultCells());
      setDirty(false);
      setStatusMsg(null);
    }
  }, [activeNotebook?.id]);

  function updateCell(id: string, patch: Partial<NotebookCell>) {
    setCells((prev) => prev.map((c) => (c.id === id ? { ...c, ...patch } : c)));
    setDirty(true);
  }

  function addCell(type: NotebookCell['type']) {
    setCells((prev) => [...prev, makeCell(type)]);
    setDirty(true);
  }

  function deleteCell(id: string) {
    setCells((prev) => (prev.length > 1 ? prev.filter((c) => c.id !== id) : prev));
    setDirty(true);
  }

  function moveCell(idx: number, delta: -1 | 1) {
    const next = idx + delta;
    if (next < 0 || next >= cells.length) return;
    setCells((prev) => {
      const copy = [...prev];
      const [item] = copy.splice(idx, 1);
      copy.splice(next, 0, item);
      return copy;
    });
    setDirty(true);
  }

  async function runCell(cell: NotebookCell): Promise<NotebookCell> {
    if (cell.type === 'markdown') {
      const count = execCounterRef.current++;
      setPreviewMd((prev) => ({ ...prev, [cell.id]: true }));
      const updated: NotebookCell = { ...cell, exec_count: count, duration_ms: 0 };
      setCells((prev) => prev.map((c) => (c.id === cell.id ? updated : c)));
      return updated;
    }
    if (!cell.source.trim()) return cell;

    setRunningCellId(cell.id);
    const count = execCounterRef.current++;

    // Bridge the most recent SQL cell output into Python as `last_sql_rows`
    let lastSQLRows: Record<string, unknown>[] = [];
    if (cell.type === 'python') {
      const priorSQL = [...cells].reverse().find((c) => c.type === 'sql' && c.result && c.result.rows.length > 0);
      if (priorSQL?.result) {
        const cols = priorSQL.result.columns;
        lastSQLRows = priorSQL.result.rows.slice(0, 200).map((row) => {
          const obj: Record<string, unknown> = {};
          cols.forEach((col, i) => {
            obj[col.name] = row[i];
          });
          return obj;
        });
      }
    }

    const res = await apiFetch<{
      kind?: 'table' | 'text' | 'error';
      result?: QueryResult;
      stdout?: string;
      stderr?: string;
      error?: string;
      duration_ms?: number;
    }>('/notebooks/run-cell', {
      method: 'POST',
      body: JSON.stringify({
        workspace_id: workspaceId,
        type: cell.type,
        source: cell.source,
        last_sql_rows: lastSQLRows,
      }),
    });

    setRunningCellId(null);

    const updated: NotebookCell = {
      ...cell,
      exec_count: count,
      duration_ms: res.data.duration_ms,
      result: res.data.kind === 'table' ? res.data.result ?? null : null,
      stdout: res.data.stdout ?? '',
      stderr: res.data.stderr ?? '',
      error: !res.ok || res.data.kind === 'error' ? res.data.error ?? 'Cell execution failed.' : undefined,
    };

    setCells((prev) => prev.map((c) => (c.id === cell.id ? updated : c)));
    setDirty(true);
    return updated;
  }

  async function restartKernel() {
    await apiFetch('/notebooks/restart-kernel', {
      method: 'POST',
      body: JSON.stringify({ workspace_id: workspaceId }),
    });
    execCounterRef.current = 1;
    setStatusMsg('Python kernel restarted (state cleared).');
  }

  async function runAllCells() {
    setRunningAll(true);
    setStatusMsg(null);
    const snapshot = [...cells];
    for (const c of snapshot) {
      await runCell(c);
    }
    setRunningAll(false);
  }

  async function saveNotebook() {
    if (!name.trim()) return;
    setSaving(true);
    setStatusMsg(null);

    // Strip oversized row payloads when persisting cells (keep up to 100 rows per SQL cell)
    const compactCells = cells.map((c) => ({
      ...c,
      result: c.result
        ? { ...c.result, rows: c.result.rows.slice(0, 100) }
        : undefined,
    }));

    const payload = {
      name: name.trim(),
      cells_json: JSON.stringify(compactCells),
    };

    if (activeNotebook) {
      const res = await apiFetch<Notebook & { message?: string }>(
        `/notebooks/${activeNotebook.id}`,
        { method: 'PUT', body: JSON.stringify(payload) },
      );
      setSaving(false);
      if (res.ok) {
        setDirty(false);
        setStatusMsg('Notebook saved.');
        onSaved(res.data, false);
      } else {
        setStatusMsg(res.data.message ?? 'Failed to save notebook.');
      }
      return;
    }

    const res = await apiFetch<Notebook & { message?: string }>(
      `/workspaces/${workspaceId}/notebooks`,
      { method: 'POST', body: JSON.stringify(payload) },
    );
    setSaving(false);
    if (res.ok) {
      setDirty(false);
      setStatusMsg('Notebook created in workspace.');
      onSaved(res.data, true);
    } else {
      setStatusMsg(res.data.message ?? 'Failed to create notebook.');
    }
  }

  function handleImportIpynb(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      try {
        const doc = JSON.parse(String(reader.result ?? '{}')) as {
          cells?: Array<{
            cell_type?: string;
            source?: string | string[];
            metadata?: { duckdb_query_cell_type?: string };
          }>;
        };
        const imported: NotebookCell[] = (doc.cells ?? []).map((c) => {
          const text = Array.isArray(c.source) ? c.source.join('') : String(c.source ?? '');
          if (c.cell_type === 'markdown') {
            return makeCell('markdown', text);
          }
          if (c.metadata?.duckdb_query_cell_type === 'sql') {
            return makeCell('sql', text);
          }
          return makeCell('python', text);
        });
        if (imported.length > 0) {
          setName(file.name.replace(/\.ipynb$/i, ''));
          setCells(imported);
          setDirty(true);
          setStatusMsg(`Imported ${imported.length} cells from ${file.name}.`);
        }
      } catch {
        setStatusMsg('Invalid .ipynb file.');
      }
    };
    reader.readAsText(file);
    e.target.value = '';
  }

  function handleCellKeyDown(e: KeyboardEvent<HTMLTextAreaElement>, cell: NotebookCell) {
    if (e.shiftKey && e.key === 'Enter') {
      e.preventDefault();
      void runCell(cell);
    }
  }

  return (
    <div className="flex h-full flex-col overflow-hidden">
      {/* Notebook Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-white/[0.02] px-4 py-2.5 text-xs">
        <div className="flex items-center gap-2">
          <BookOpen className="h-4 w-4 text-cyan-400" />
          <input
            type="text"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setDirty(true);
            }}
            className="w-52 rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-2.5 py-1 font-display text-xs font-semibold text-slate-900 dark:text-white focus:outline-none focus:border-cyan-400"
          />
          {dirty && (
            <span className="h-2 w-2 rounded-full bg-amber-400" title="Unsaved changes" />
          )}
          <button
            type="button"
            onClick={() => void saveNotebook()}
            disabled={saving}
            className="inline-flex items-center gap-1 rounded-lg neon-cyan-btn disabled:opacity-50 px-2.5 py-1 text-xs font-semibold text-slate-950 cursor-pointer"
          >
            <Save className="h-3.5 w-3.5" />
            {saving ? 'Saving...' : 'Save'}
          </button>
          <button
            type="button"
            onClick={() => void runAllCells()}
            disabled={runningAll || runningCellId !== null}
            className="inline-flex items-center gap-1 rounded-lg border border-emerald-500/35 bg-emerald-500/10 hover:bg-emerald-500/20 disabled:opacity-50 px-2.5 py-1 text-xs font-semibold text-emerald-700 dark:text-emerald-300 cursor-pointer"
          >
            {runningAll ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5 fill-current" />}
            Run All
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => addCell('sql')}
            className="inline-flex items-center gap-1 rounded-lg border border-cyan-500/30 bg-cyan-500/10 hover:bg-cyan-500/20 px-2 py-1 text-[11px] font-medium text-cyan-700 dark:text-cyan-300 cursor-pointer"
          >
            <Plus className="h-3 w-3" /> SQL
          </button>
          <button
            type="button"
            onClick={() => addCell('python')}
            className="inline-flex items-center gap-1 rounded-lg border border-amber-500/30 bg-amber-500/10 hover:bg-amber-500/20 px-2 py-1 text-[11px] font-medium text-amber-700 dark:text-amber-300 cursor-pointer"
          >
            <Plus className="h-3 w-3" /> Python
          </button>
          <button
            type="button"
            onClick={() => addCell('markdown')}
            className="inline-flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-500/10 hover:bg-indigo-500/20 px-2 py-1 text-[11px] font-medium text-indigo-700 dark:text-indigo-300 cursor-pointer"
          >
            <Plus className="h-3 w-3" /> Markdown
          </button>

          <div className="h-4 w-px bg-slate-300 dark:bg-white/10 mx-1" />

          <label className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] hover:border-cyan-400 px-2 py-1 text-[11px] font-medium text-slate-700 dark:text-slate-300 cursor-pointer">
            <Upload className="h-3 w-3" />
            Import .ipynb
            <input
              type="file"
              accept=".ipynb,application/json"
              className="hidden"
              onChange={handleImportIpynb}
            />
          </label>

          {activeNotebook && (
            <a
              href={`/notebooks/${activeNotebook.id}/export`}
              className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] hover:border-cyan-400 px-2 py-1 text-[11px] font-medium text-slate-700 dark:text-slate-300"
            >
              <Download className="h-3 w-3" />
              Export .ipynb
            </a>
          )}

          <button
            type="button"
            onClick={() => void restartKernel()}
            title="Restart persistent Python kernel"
            className="inline-flex items-center gap-1 rounded-lg border border-amber-500/30 bg-amber-500/10 hover:bg-amber-500/20 px-2 py-1 text-[11px] font-medium text-amber-700 dark:text-amber-300 cursor-pointer"
          >
            <RotateCcw className="h-3 w-3" />
            Restart Kernel
          </button>

          <button
            type="button"
            onClick={onNew}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 px-2 py-1 text-[11px] text-slate-500 hover:text-slate-900 dark:hover:text-white cursor-pointer"
          >
            New
          </button>
        </div>
      </div>

      {statusMsg && (
        <div className="border-b border-cyan-500/20 bg-cyan-500/10 px-4 py-1.5 font-mono text-[11px] text-cyan-700 dark:text-cyan-300">
          {statusMsg}
        </div>
      )}

      {/* Cells List */}
      <div className="flex-1 overflow-auto p-4 space-y-3">
        {cells.map((cell, idx) => {
          const isRunning = runningCellId === cell.id;
          const isPreview = cell.type === 'markdown' && !!previewMd[cell.id];
          const railColor =
            cell.type === 'sql'
              ? 'border-l-cyan-400'
              : cell.type === 'python'
                ? 'border-l-amber-400'
                : 'border-l-indigo-400';

          return (
            <div
              key={cell.id}
              className={`rounded-xl border border-slate-200 dark:border-white/10 border-l-4 ${railColor} bg-white/75 dark:bg-black/30 overflow-hidden shadow-sm`}
            >
              {/* Cell Header */}
              <div className="flex items-center justify-between border-b border-slate-200/70 dark:border-white/[0.06] bg-slate-50/70 dark:bg-white/[0.02] px-3 py-1.5 text-[11px]">
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => void runCell(cell)}
                    disabled={isRunning}
                    title="Run cell (Shift + Enter)"
                    className="inline-flex items-center gap-1 rounded-md bg-cyan-500/15 hover:bg-cyan-500/25 border border-cyan-500/30 px-2 py-0.5 font-mono text-[10px] font-semibold text-cyan-700 dark:text-cyan-300 cursor-pointer"
                  >
                    {isRunning ? (
                      <Loader2 className="h-3 w-3 animate-spin" />
                    ) : (
                      <Play className="h-3 w-3 fill-current" />
                    )}
                    {cell.exec_count ? `[${cell.exec_count}]` : 'Run'}
                  </button>

                  <span className="inline-flex items-center gap-1 font-mono text-[10px] uppercase tracking-wider text-slate-500 dark:text-slate-400">
                    {cell.type === 'sql' && <Database className="h-3 w-3 text-cyan-400" />}
                    {cell.type === 'python' && <Code2 className="h-3 w-3 text-amber-400" />}
                    {cell.type === 'markdown' && <FileText className="h-3 w-3 text-indigo-400" />}
                    {cell.type}
                  </span>

                  {cell.duration_ms !== undefined && (
                    <span className="font-mono text-[10px] text-emerald-500 dark:text-emerald-400">
                      {cell.duration_ms}ms
                    </span>
                  )}
                </div>

                <div className="flex items-center gap-1">
                  {cell.type === 'markdown' && (
                    <button
                      type="button"
                      onClick={() =>
                        setPreviewMd((prev) => ({ ...prev, [cell.id]: !prev[cell.id] }))
                      }
                      className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] text-slate-500 hover:text-cyan-400 cursor-pointer"
                    >
                      {isPreview ? <Pencil className="h-3 w-3" /> : <Eye className="h-3 w-3" />}
                      {isPreview ? 'Edit' : 'Preview'}
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => moveCell(idx, -1)}
                    disabled={idx === 0}
                    className="rounded p-1 text-slate-400 hover:text-slate-200 disabled:opacity-30 cursor-pointer"
                  >
                    <ArrowUp className="h-3 w-3" />
                  </button>
                  <button
                    type="button"
                    onClick={() => moveCell(idx, 1)}
                    disabled={idx === cells.length - 1}
                    className="rounded p-1 text-slate-400 hover:text-slate-200 disabled:opacity-30 cursor-pointer"
                  >
                    <ArrowDown className="h-3 w-3" />
                  </button>
                  <button
                    type="button"
                    onClick={() => deleteCell(cell.id)}
                    className="rounded p-1 text-slate-400 hover:text-rose-400 cursor-pointer"
                  >
                    <Trash2 className="h-3 w-3" />
                  </button>
                </div>
              </div>

              {/* Cell Body */}
              {isPreview ? (
                <div
                  className="p-3.5 space-y-1 cursor-pointer"
                  onDoubleClick={() => setPreviewMd((prev) => ({ ...prev, [cell.id]: false }))}
                >
                  {renderMarkdownLines(cell.source)}
                </div>
              ) : (
                <textarea
                  value={cell.source}
                  onChange={(e) => updateCell(cell.id, { source: e.target.value })}
                  onKeyDown={(e) => handleCellKeyDown(e, cell)}
                  rows={Math.max(2, Math.min(12, cell.source.split('\n').length + 1))}
                  spellCheck={false}
                  placeholder={
                    cell.type === 'sql'
                      ? 'SELECT * FROM ... (Shift + Enter to run)'
                      : cell.type === 'python'
                        ? 'print("hello")  # Shift + Enter to run'
                        : '# Markdown heading...'
                  }
                  className="w-full resize-y bg-transparent p-3 font-mono text-xs leading-relaxed text-slate-900 dark:text-cyan-50 placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:outline-none"
                />
              )}

              {/* Cell Inline Output */}
              {cell.error && (
                <div className="border-t border-rose-500/30 bg-rose-500/10 px-3 py-2 font-mono text-xs text-rose-600 dark:text-rose-300 whitespace-pre-wrap">
                  {cell.error}
                </div>
              )}

              {cell.result && (
                <div className="border-t border-slate-200 dark:border-white/10 max-h-64 overflow-auto">
                  <DataGrid columns={cell.result.columns} rows={cell.result.rows} />
                </div>
              )}

              {(cell.stdout || cell.stderr) && (
                <div className="border-t border-slate-200 dark:border-white/10 bg-slate-950/90 px-3.5 py-2.5 font-mono text-xs space-y-1">
                  {cell.stdout && (
                    <pre className="text-emerald-300 whitespace-pre-wrap">{cell.stdout}</pre>
                  )}
                  {cell.stderr && (
                    <pre className="text-rose-300 whitespace-pre-wrap">{cell.stderr}</pre>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
