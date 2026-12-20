import { Terminal, Trash2, X } from 'lucide-react';
import { memo, useEffect, useRef, type FormEvent, type KeyboardEvent } from 'react';
import type { DataSource, WorkspaceTableInfo } from '../../types';
import { useTerminal } from './useTerminal';

export interface TerminalDrawerProps {
  workspaceId: number;
  sources: DataSource[];
  workspaceTables: WorkspaceTableInfo[];
  onRefreshTables?: () => void;
  onQuerySucceeded?: () => void;
}

function TerminalDrawer({
  workspaceId,
  sources,
  workspaceTables,
  onRefreshTables,
  onQuerySucceeded,
}: TerminalDrawerProps) {
  const {
    open,
    setOpen,
    toggleOpen,
    input,
    setInput,
    running,
    entries,
    executeCommand,
    navigateHistory,
    clear,
  } = useTerminal({
    workspaceId,
    sources,
    workspaceTables,
    onRefreshTables,
    onQuerySucceeded,
  });

  const inputRef = useRef<HTMLInputElement>(null);
  const outputRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (open) {
      inputRef.current?.focus();
    }
  }, [open]);

  useEffect(() => {
    if (open && outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [entries, open]);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (running || !input.trim()) return;
    void executeCommand(input);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      navigateHistory('up');
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      navigateHistory('down');
    } else if (e.key === 'Escape') {
      e.preventDefault();
      setOpen(false);
    }
  };

  if (!open) {
    return (
      <button
        type="button"
        onClick={toggleOpen}
        aria-label="Open Terminal"
        title="Open DuckDB Terminal (Ctrl+`)"
        className="fixed bottom-4 right-4 z-40 inline-flex items-center gap-1.5 rounded-xl border border-slate-300/80 dark:border-white/15 bg-white/90 dark:bg-slate-900/90 px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 shadow-lg backdrop-blur-md hover:border-cyan-500/50 hover:text-cyan-600 dark:hover:text-cyan-300 transition cursor-pointer"
      >
        <Terminal className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
        <span>Terminal</span>
        <kbd className="rounded border border-slate-300 dark:border-white/15 px-1 font-mono text-[10px] text-slate-500 dark:text-slate-400">
          ^`
        </kbd>
      </button>
    );
  }

  return (
    <section
      aria-label="DuckDB Terminal"
      className="fixed inset-x-3 bottom-3 z-40 flex h-80 flex-col overflow-hidden rounded-2xl border border-slate-300/80 dark:border-white/15 bg-slate-950/95 text-slate-100 shadow-2xl backdrop-blur-md"
    >
      <div className="flex h-9 shrink-0 items-center justify-between border-b border-white/10 bg-slate-900/90 px-3">
        <div className="flex items-center gap-2 text-xs font-semibold text-slate-200">
          <Terminal className="h-3.5 w-3.5 text-cyan-400" />
          <span>DuckDB Terminal</span>
          <span className="font-mono text-[10px] font-normal text-slate-400">
            .tables · .schema · .sources · .help · .clear
          </span>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={clear}
            title="Clear terminal"
            aria-label="Clear terminal"
            className="rounded-lg p-1 text-slate-400 hover:bg-white/10 hover:text-slate-200 cursor-pointer"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => setOpen(false)}
            title="Close terminal (Esc)"
            aria-label="Close terminal"
            className="rounded-lg p-1 text-slate-400 hover:bg-white/10 hover:text-slate-200 cursor-pointer"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div
        ref={outputRef}
        className="flex-1 overflow-y-auto px-3 py-2 font-mono text-xs leading-relaxed space-y-1.5"
      >
        {entries.map((entry) => {
          if (entry.kind === 'command') {
            return (
              <div key={entry.id} className="flex gap-2 text-cyan-300">
                <span className="select-none text-emerald-400">ducklens&gt;</span>
                <span className="whitespace-pre-wrap break-all">{entry.content}</span>
              </div>
            );
          }
          if (entry.kind === 'error') {
            return (
              <pre
                key={entry.id}
                className="whitespace-pre-wrap break-words text-rose-300"
              >
                {entry.content}
              </pre>
            );
          }
          return (
            <div key={entry.id} className="space-y-0.5">
              <pre className="overflow-x-auto whitespace-pre text-slate-200">
                {entry.content}
              </pre>
              {entry.meta && (
                <div className="text-[10px] text-slate-400">{entry.meta}</div>
              )}
            </div>
          );
        })}
      </div>

      <form
        onSubmit={handleSubmit}
        className="flex shrink-0 items-center gap-2 border-t border-white/10 bg-slate-900/70 px-3 py-2"
      >
        <span className="select-none font-mono text-xs text-emerald-400">ducklens&gt;</span>
        <input
          ref={inputRef}
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={handleKeyDown}
          disabled={running}
          placeholder={running ? 'Running query...' : 'Enter SQL or .help'}
          aria-label="Terminal command input"
          className="flex-1 bg-transparent font-mono text-xs text-slate-100 placeholder:text-slate-500 focus:outline-none disabled:opacity-60"
          autoComplete="off"
          spellCheck={false}
        />
        <button
          type="submit"
          disabled={running || !input.trim()}
          className="rounded-lg bg-cyan-500/20 px-2.5 py-1 font-mono text-[11px] font-medium text-cyan-300 hover:bg-cyan-500/30 disabled:opacity-40 cursor-pointer"
        >
          {running ? 'Running' : 'Run'}
        </button>
      </form>
    </section>
  );
}

export default memo(TerminalDrawer);
