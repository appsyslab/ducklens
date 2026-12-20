import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type { DataSource, QueryResult, WorkspaceTableInfo } from '../../types';

export type TerminalEntryKind = 'command' | 'table' | 'text' | 'error';

export interface TerminalEntry {
  id: string;
  kind: TerminalEntryKind;
  content: string;
  meta?: string;
}

export interface UseTerminalOptions {
  workspaceId: number;
  sources: DataSource[];
  workspaceTables: WorkspaceTableInfo[];
  onRefreshTables?: () => void;
  onQuerySucceeded?: () => void;
}

const HELP_TEXT = [
  'DuckLens Embedded SQL / CLI Terminal',
  '',
  'Meta-commands:',
  '  .tables           List workspace tables and views',
  '  .schema <table>   Show columns and types for a table or source',
  '  .sources          List attached data sources in this workspace',
  '  .help             Show this help message',
  '  .clear            Clear terminal output',
  '',
  'Any other input is executed directly as DuckDB SQL via /queries/execute.',
  'Shortcuts: Up/Down for command history, Ctrl/Cmd+` to toggle drawer.',
].join('\n');

const MAX_DISPLAY_CELL_WIDTH = 40;

function stringifyCell(value: unknown): string {
  if (value === null || value === undefined) return 'NULL';
  if (typeof value === 'object') {
    try {
      return JSON.stringify(value);
    } catch {
      return String(value);
    }
  }
  return String(value);
}

function truncateCell(text: string, maxWidth = MAX_DISPLAY_CELL_WIDTH): string {
  if (text.length <= maxWidth) return text;
  return `${text.slice(0, maxWidth - 1)}…`;
}

export function formatAsciiTable(headers: string[], rows: unknown[][]): string {
  if (headers.length === 0) return '(0 columns)';

  const normalizedRows = rows.map((row) =>
    headers.map((_, idx) => truncateCell(stringifyCell(row[idx]))),
  );

  const widths = headers.map((header, colIdx) => {
    let max = truncateCell(header).length;
    for (const row of normalizedRows) {
      if (row[colIdx].length > max) max = row[colIdx].length;
    }
    return max;
  });

  const border = `+${widths.map((w) => '-'.repeat(w + 2)).join('+')}+`;
  const formatLine = (cells: string[]) =>
    `| ${cells.map((cell, idx) => cell.padEnd(widths[idx], ' ')).join(' | ')} |`;

  const lines = [border, formatLine(headers.map((h) => truncateCell(h))), border];
  for (const row of normalizedRows) {
    lines.push(formatLine(row));
  }
  lines.push(border);
  return lines.join('\n');
}

function createId(): string {
  return `term_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
}

function isDdlLike(sql: string): boolean {
  return /^\s*(CREATE|DROP|ALTER|TRUNCATE|INSERT|UPDATE|DELETE|ATTACH|DETACH)\b/i.test(sql);
}

function makeWelcomeEntry(): TerminalEntry {
  return {
    id: 'welcome',
    kind: 'text',
    content: 'DuckLens Terminal ready. Type SQL or .help for meta-commands.',
  };
}

export function useTerminal({
  workspaceId,
  sources,
  workspaceTables,
  onRefreshTables,
  onQuerySucceeded,
}: UseTerminalOptions) {
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState('');
  const [running, setRunning] = useState(false);
  const [entries, setEntries] = useState<TerminalEntry[]>(() => [makeWelcomeEntry()]);
  const [history, setHistory] = useState<string[]>([]);
  const [historyIndex, setHistoryIndex] = useState<number>(-1);
  const draftRef = useRef('');

  const sourcesRef = useRef(sources);
  sourcesRef.current = sources;
  const tablesRef = useRef(workspaceTables);
  tablesRef.current = workspaceTables;
  const onRefreshTablesRef = useRef(onRefreshTables);
  onRefreshTablesRef.current = onRefreshTables;
  const onQuerySucceededRef = useRef(onQuerySucceeded);
  onQuerySucceededRef.current = onQuerySucceeded;

  // Toggle terminal with Ctrl+` or Cmd+`
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key === '`') {
        e.preventDefault();
        setOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, []);

  const appendEntries = useCallback((next: TerminalEntry[]) => {
    setEntries((prev) => [...prev, ...next]);
  }, []);

  const clear = useCallback(() => {
    setEntries([makeWelcomeEntry()]);
  }, []);

  const toggleOpen = useCallback(() => {
    setOpen((prev) => !prev);
  }, []);

  const runSqlCommand = useCallback(
    async (sql: string) => {
      setRunning(true);
      try {
        const qid = `term_q_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
        const res = await apiFetch<{ result?: QueryResult; error?: string }>('/queries/execute', {
          method: 'POST',
          body: JSON.stringify({
            workspace_id: workspaceId,
            query_id: qid,
            sql,
            params: [],
            max_rows: 100,
            profile: false,
          }),
        });

        if (!res.ok || res.data.error) {
          appendEntries([
            {
              id: createId(),
              kind: 'error',
              content: res.data.error || `Query failed (HTTP ${res.status})`,
            },
          ]);
          return;
        }

        const result = res.data.result;
        if (!result) {
          appendEntries([
            {
              id: createId(),
              kind: 'text',
              content: 'OK (no rows returned).',
            },
          ]);
          return;
        }

        if (isDdlLike(sql)) {
          onRefreshTablesRef.current?.();
        }
        onQuerySucceededRef.current?.();

        if (!result.columns || result.columns.length === 0) {
          appendEntries([
            {
              id: createId(),
              kind: 'text',
              content: 'OK.',
              meta: `${result.duration_ms} ms`,
            },
          ]);
          return;
        }

        const headers = result.columns.map((c) => c.name);
        const tableText = formatAsciiTable(headers, result.rows ?? []);
        const suffix = result.truncated ? ' (truncated to 100 rows)' : '';
        appendEntries([
          {
            id: createId(),
            kind: 'table',
            content: tableText,
            meta: `${result.row_count} row${result.row_count === 1 ? '' : 's'}${suffix} · ${result.duration_ms} ms`,
          },
        ]);
      } catch (err) {
        appendEntries([
          {
            id: createId(),
            kind: 'error',
            content: err instanceof Error ? err.message : 'Network error executing query',
          },
        ]);
      } finally {
        setRunning(false);
      }
    },
    [workspaceId, appendEntries],
  );

  const executeCommand = useCallback(
    async (raw: string) => {
      const trimmed = raw.trim();
      if (!trimmed) return;

      setHistory((prev) => (prev[prev.length - 1] === trimmed ? prev : [...prev, trimmed]));
      setHistoryIndex(-1);
      draftRef.current = '';
      setInput('');

      if (trimmed === '.clear') {
        clear();
        return;
      }

      appendEntries([
        {
          id: createId(),
          kind: 'command',
          content: trimmed,
        },
      ]);

      if (trimmed === '.help') {
        appendEntries([{ id: createId(), kind: 'text', content: HELP_TEXT }]);
        return;
      }

      if (trimmed === '.tables') {
        const tables = tablesRef.current;
        if (tables.length === 0) {
          appendEntries([
            { id: createId(), kind: 'text', content: 'No workspace tables found.' },
          ]);
          return;
        }
        const rows = tables.map((t) => [
          t.schema ? `${t.schema}.${t.name}` : t.name,
          t.type,
          t.row_count ?? '-',
          t.columns.length,
        ]);
        appendEntries([
          {
            id: createId(),
            kind: 'table',
            content: formatAsciiTable(['table', 'type', 'rows', 'columns'], rows),
            meta: `${tables.length} table${tables.length === 1 ? '' : 's'}`,
          },
        ]);
        return;
      }

      if (trimmed === '.sources') {
        const currentSources = sourcesRef.current;
        if (currentSources.length === 0) {
          appendEntries([
            { id: createId(), kind: 'text', content: 'No sources attached to this workspace.' },
          ]);
          return;
        }
        const rows = currentSources.map((s) => [s.name, s.format, s.source_type, s.path]);
        appendEntries([
          {
            id: createId(),
            kind: 'table',
            content: formatAsciiTable(['name', 'format', 'type', 'path'], rows),
            meta: `${currentSources.length} source${currentSources.length === 1 ? '' : 's'}`,
          },
        ]);
        return;
      }

      if (trimmed === '.schema' || trimmed.startsWith('.schema ')) {
        const target = trimmed.slice('.schema'.length).trim().replace(/^["']|["']$/g, '');
        if (!target) {
          appendEntries([
            { id: createId(), kind: 'error', content: 'Usage: .schema <table>' },
          ]);
          return;
        }
        const normalized = target.toLowerCase();
        const match = tablesRef.current.find(
          (t) =>
            t.name.toLowerCase() === normalized ||
            `${t.schema}.${t.name}`.toLowerCase() === normalized,
        );
        if (match) {
          const rows = match.columns.map((c) => [c.name, c.type]);
          appendEntries([
            {
              id: createId(),
              kind: 'table',
              content: formatAsciiTable(['column', 'type'], rows),
              meta: `${match.schema ? `${match.schema}.` : ''}${match.name} (${match.columns.length} columns)`,
            },
          ]);
          return;
        }
        const safeIdent = target.replace(/"/g, '""');
        await runSqlCommand(`DESCRIBE "${safeIdent}"`);
        return;
      }

      if (trimmed.startsWith('.')) {
        appendEntries([
          {
            id: createId(),
            kind: 'error',
            content: `Unknown meta-command "${trimmed.split(/\s+/)[0]}". Type .help for available commands.`,
          },
        ]);
        return;
      }

      await runSqlCommand(trimmed);
    },
    [appendEntries, clear, runSqlCommand],
  );

  const navigateHistory = useCallback(
    (direction: 'up' | 'down') => {
      if (history.length === 0) return;

      if (direction === 'up') {
        if (historyIndex === -1) {
          draftRef.current = input;
          const nextIdx = history.length - 1;
          setHistoryIndex(nextIdx);
          setInput(history[nextIdx]);
        } else if (historyIndex > 0) {
          const nextIdx = historyIndex - 1;
          setHistoryIndex(nextIdx);
          setInput(history[nextIdx]);
        }
        return;
      }

      if (historyIndex === -1) return;
      if (historyIndex < history.length - 1) {
        const nextIdx = historyIndex + 1;
        setHistoryIndex(nextIdx);
        setInput(history[nextIdx]);
      } else {
        setHistoryIndex(-1);
        setInput(draftRef.current);
      }
    },
    [history, historyIndex, input],
  );

  return {
    open,
    setOpen,
    toggleOpen,
    input,
    setInput,
    running,
    entries,
    history,
    executeCommand,
    navigateHistory,
    clear,
  };
}
