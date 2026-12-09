import { useEffect, useMemo, useState } from 'react';
import {
  Braces,
  Check,
  ChevronDown,
  ChevronRight,
  Code2,
  Copy,
  FileCode2,
  ListTree,
  X,
} from 'lucide-react';
import { stringifyCellValue } from '../lib/gridExport';

export type NestedKind = 'struct' | 'list' | 'map' | 'json' | 'scalar' | 'null';

export interface CellInspection {
  kind: NestedKind;
  isNested: boolean;
  badge: string | null;
  parsed: unknown;
  preview: string;
}

export interface InspectedCell {
  rowIndex: number; // 0-based index in current grid view
  colIndex: number; // original column index
  columnName: string;
  columnType: string;
  value: unknown;
}

function detectTypeKind(colType?: string): NestedKind | null {
  if (!colType) return null;
  const upper = colType.trim().toUpperCase();
  if (upper.startsWith('STRUCT') || upper.startsWith('ROW')) return 'struct';
  if (upper.startsWith('MAP')) return 'map';
  if (upper.startsWith('LIST') || upper.endsWith('[]') || upper.startsWith('ARRAY')) return 'list';
  if (upper === 'JSON' || upper.includes('JSON')) return 'json';
  return null;
}

function tryParseJsonString(val: string): { ok: true; value: unknown } | { ok: false } {
  const trimmed = val.trim();
  if (
    (trimmed.startsWith('{') && trimmed.endsWith('}')) ||
    (trimmed.startsWith('[') && trimmed.endsWith(']'))
  ) {
    try {
      const parsed: unknown = JSON.parse(trimmed);
      if (parsed !== null && typeof parsed === 'object') {
        return { ok: true, value: parsed };
      }
    } catch {
      return { ok: false };
    }
  }
  return { ok: false };
}

function buildCompactPreview(val: unknown): string {
  if (Array.isArray(val)) {
    const count = val.length;
    if (count === 0) return '[]';
    const sample = val
      .slice(0, 3)
      .map((item) => {
        if (item === null || item === undefined) return 'null';
        if (typeof item === 'object') return Array.isArray(item) ? '[…]' : '{…}';
        const s = String(item);
        return s.length > 16 ? `${s.slice(0, 15)}…` : s;
      })
      .join(', ');
    return count > 3 ? `[${sample}, …] (${count})` : `[${sample}]`;
  }
  if (val !== null && typeof val === 'object') {
    const entries = Object.entries(val as Record<string, unknown>);
    const count = entries.length;
    if (count === 0) return '{}';
    const sample = entries
      .slice(0, 2)
      .map(([k, v]) => {
        const vs =
          v === null || v === undefined
            ? 'null'
            : typeof v === 'object'
              ? Array.isArray(v)
                ? '[…]'
                : '{…}'
              : String(v).length > 14
                ? `${String(v).slice(0, 13)}…`
                : String(v);
        return `${k}: ${vs}`;
      })
      .join(', ');
    return count > 2 ? `{${sample}, …} (${count})` : `{${sample}}`;
  }
  return stringifyCellValue(val);
}

export function inspectCellValue(val: unknown, colType?: string): CellInspection {
  if (val === null || val === undefined) {
    return { kind: 'null', isNested: false, badge: null, parsed: null, preview: 'NULL' };
  }

  const metaKind = detectTypeKind(colType);

  if (typeof val === 'object') {
    const kind: NestedKind =
      metaKind ?? (Array.isArray(val) ? 'list' : 'struct');
    const badge =
      kind === 'struct'
        ? 'STRUCT'
        : kind === 'map'
          ? 'MAP'
          : kind === 'list'
            ? 'LIST'
            : 'JSON';
    return {
      kind,
      isNested: true,
      badge,
      parsed: val,
      preview: buildCompactPreview(val),
    };
  }

  if (typeof val === 'string') {
    const parsed = tryParseJsonString(val);
    if (parsed.ok) {
      const kind: NestedKind =
        metaKind ?? (Array.isArray(parsed.value) ? 'list' : 'json');
      const badge =
        kind === 'struct'
          ? 'STRUCT'
          : kind === 'map'
            ? 'MAP'
            : kind === 'list'
              ? 'LIST'
              : 'JSON';
      return {
        kind,
        isNested: true,
        badge,
        parsed: parsed.value,
        preview: buildCompactPreview(parsed.value),
      };
    }
  }

  return {
    kind: 'scalar',
    isNested: false,
    badge: null,
    parsed: val,
    preview: stringifyCellValue(val),
  };
}

interface TreeNodeProps {
  label?: string;
  value: unknown;
  path: string;
  depth: number;
  expandAllSignal: number | null;
  copiedKey: string | null;
  onCopy: (text: string, key: string) => void;
}

function formatChildPath(parentPath: string, key: string, isArrayIndex: boolean): string {
  if (isArrayIndex) {
    return `${parentPath}[${key}]`;
  }
  if (/^[A-Za-z_$][A-Za-z0-9_$]*$/.test(key)) {
    return `${parentPath}.${key}`;
  }
  return `${parentPath}[${JSON.stringify(key)}]`;
}

function TreeNode({
  label,
  value,
  path,
  depth,
  expandAllSignal,
  copiedKey,
  onCopy,
}: TreeNodeProps) {
  const isObject = value !== null && typeof value === 'object';
  const isArray = Array.isArray(value);
  const [expanded, setExpanded] = useState(depth < 2);

  useEffect(() => {
    if (expandAllSignal === null) return;
    setExpanded(expandAllSignal > 0);
  }, [expandAllSignal]);

  const copyValueText = useMemo(() => {
    if (value === null || value === undefined) return 'null';
    if (typeof value === 'object') {
      try {
        return JSON.stringify(value, null, 2);
      } catch {
        return String(value);
      }
    }
    return String(value);
  }, [value]);

  if (!isObject) {
    const isNull = value === null || value === undefined;
    const isNumber = typeof value === 'number';
    const isBoolean = typeof value === 'boolean';
    const valueClass = isNull
      ? 'italic text-slate-400 dark:text-slate-500'
      : isNumber
        ? 'text-amber-700 dark:text-amber-300'
        : isBoolean
          ? 'text-purple-700 dark:text-purple-300'
          : 'text-emerald-700 dark:text-emerald-300';

    const displayVal = isNull
      ? 'null'
      : typeof value === 'string'
        ? JSON.stringify(value)
        : String(value);

    const valKey = `val:${path}`;
    const pathKey = `path:${path}`;

    return (
      <div className="group flex items-start justify-between gap-2 rounded-md px-2 py-1 hover:bg-slate-100/80 dark:hover:bg-white/[0.05]">
        <div className="min-w-0 flex-1 font-mono text-xs break-all">
          {label !== undefined && (
            <span className="text-cyan-700 dark:text-cyan-300">{label}: </span>
          )}
          <span className={valueClass}>{displayVal}</span>
        </div>
        <div className="flex shrink-0 items-center gap-1 opacity-0 group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
          <button
            type="button"
            onClick={() => onCopy(path, pathKey)}
            title={`Copy path (${path})`}
            className="rounded px-1.5 py-0.5 font-mono text-[10px] text-slate-500 hover:bg-slate-200/70 dark:text-slate-400 dark:hover:bg-white/10 cursor-pointer"
          >
            {copiedKey === pathKey ? 'Path copied' : 'Path'}
          </button>
          <button
            type="button"
            onClick={() => onCopy(copyValueText, valKey)}
            title="Copy leaf value"
            className="rounded p-1 text-slate-500 hover:bg-slate-200/70 dark:text-slate-400 dark:hover:bg-white/10 cursor-pointer"
          >
            {copiedKey === valKey ? (
              <Check className="h-3 w-3 text-emerald-500" />
            ) : (
              <Copy className="h-3 w-3" />
            )}
          </button>
        </div>
      </div>
    );
  }

  const entries: Array<[string, unknown]> = isArray
    ? (value as unknown[]).map((item, i) => [String(i), item])
    : Object.entries(value as Record<string, unknown>);

  const summary = isArray ? `[${entries.length}]` : `{${entries.length}}`;
  const valKey = `val:${path}`;
  const pathKey = `path:${path}`;

  return (
    <div className="font-mono text-xs">
      <div className="group flex items-center justify-between gap-2 rounded-md px-1.5 py-1 hover:bg-slate-100/80 dark:hover:bg-white/[0.05]">
        <button
          type="button"
          onClick={() => setExpanded((prev) => !prev)}
          className="flex min-w-0 flex-1 items-center gap-1.5 text-left cursor-pointer"
        >
          {expanded ? (
            <ChevronDown className="h-3.5 w-3.5 shrink-0 text-slate-400" />
          ) : (
            <ChevronRight className="h-3.5 w-3.5 shrink-0 text-slate-400" />
          )}
          {label !== undefined && (
            <span className="truncate text-cyan-700 dark:text-cyan-300">{label}</span>
          )}
          <span className="rounded bg-slate-200/70 dark:bg-white/10 px-1.5 py-0.5 text-[10px] text-slate-600 dark:text-slate-300">
            {summary}
          </span>
        </button>

        <div className="flex shrink-0 items-center gap-1 opacity-0 group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
          <button
            type="button"
            onClick={() => onCopy(path, pathKey)}
            title={`Copy path (${path})`}
            className="rounded px-1.5 py-0.5 text-[10px] text-slate-500 hover:bg-slate-200/70 dark:text-slate-400 dark:hover:bg-white/10 cursor-pointer"
          >
            {copiedKey === pathKey ? 'Path copied' : 'Path'}
          </button>
          <button
            type="button"
            onClick={() => onCopy(copyValueText, valKey)}
            title="Copy branch JSON"
            className="rounded p-1 text-slate-500 hover:bg-slate-200/70 dark:text-slate-400 dark:hover:bg-white/10 cursor-pointer"
          >
            {copiedKey === valKey ? (
              <Check className="h-3 w-3 text-emerald-500" />
            ) : (
              <Copy className="h-3 w-3" />
            )}
          </button>
        </div>
      </div>

      {expanded && (
        <div className="ml-3.5 border-l border-slate-200 dark:border-white/10 pl-2">
          {entries.length === 0 ? (
            <div className="px-2 py-1 text-[11px] italic text-slate-400 dark:text-slate-500">
              Empty
            </div>
          ) : (
            entries.map(([k, childVal]) => (
              <TreeNode
                key={k}
                label={isArray ? `[${k}]` : k}
                value={childVal}
                path={formatChildPath(path, k, isArray)}
                depth={depth + 1}
                expandAllSignal={expandAllSignal}
                copiedKey={copiedKey}
                onCopy={onCopy}
              />
            ))
          )}
        </div>
      )}
    </div>
  );
}

interface CellInspectorDrawerProps {
  cell: InspectedCell | null;
  onClose: () => void;
  onCopyColumnSqlIn?: (colIndex: number) => void;
}

export default function CellInspectorDrawer({
  cell,
  onClose,
  onCopyColumnSqlIn,
}: CellInspectorDrawerProps) {
  const inspection = useMemo(
    () => (cell ? inspectCellValue(cell.value, cell.columnType) : null),
    [cell],
  );

  const [viewMode, setViewMode] = useState<'tree' | 'raw'>('tree');
  const [expandAllSignal, setExpandAllSignal] = useState<number | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  useEffect(() => {
    if (!cell || !inspection) return;
    setViewMode(inspection.isNested ? 'tree' : 'raw');
    setExpandAllSignal(null);
    setCopiedKey(null);
  }, [cell, inspection]);

  useEffect(() => {
    if (!cell) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [cell, onClose]);

  if (!cell || !inspection) {
    return null;
  }

  const prettyRaw = inspection.isNested
    ? JSON.stringify(inspection.parsed, null, 2)
    : stringifyCellValue(cell.value);

  function copyText(text: string, key: string) {
    navigator.clipboard.writeText(text).then(() => {
      setCopiedKey(key);
      setTimeout(() => {
        setCopiedKey((curr) => (curr === key ? null : curr));
      }, 1500);
    });
  }

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-black/50 backdrop-blur-[2px]"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-label={`Inspect cell ${cell.columnName} at row ${cell.rowIndex + 1}`}
    >
      <aside
        className="flex h-full w-full max-w-xl flex-col border-l border-slate-200 dark:border-cyan-500/25 bg-white dark:bg-[#0b1121] shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Drawer Header */}
        <div className="flex items-start justify-between gap-3 border-b border-slate-200 dark:border-white/10 px-4 py-3">
          <div className="min-w-0 space-y-1.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <Braces className="h-4 w-4 shrink-0 text-cyan-500 dark:text-cyan-400" />
              <h2 className="truncate font-mono text-sm font-semibold text-slate-900 dark:text-white">
                {cell.columnName}
              </h2>
              <span className="rounded-md border border-slate-200 dark:border-white/10 bg-slate-100 dark:bg-white/[0.06] px-1.5 py-0.5 font-mono text-[10px] text-slate-600 dark:text-slate-300">
                Row #{cell.rowIndex + 1}
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {cell.columnType && (
                <span className="rounded-md border border-cyan-500/25 bg-cyan-500/10 px-1.5 py-0.5 font-mono text-[10px] font-medium text-cyan-700 dark:text-cyan-300">
                  {cell.columnType}
                </span>
              )}
              {inspection.badge && (
                <span className="rounded-md border border-indigo-500/25 bg-indigo-500/10 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-indigo-700 dark:text-indigo-300">
                  {inspection.badge}
                </span>
              )}
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            aria-label="Close cell inspector"
            title="Close (Escape)"
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-white/10 dark:hover:text-slate-200 cursor-pointer"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Drawer Toolbar */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/80 dark:border-white/[0.08] bg-slate-50/70 dark:bg-white/[0.02] px-4 py-2 text-xs">
          <div className="flex items-center gap-1">
            {inspection.isNested && (
              <>
                <button
                  type="button"
                  onClick={() => setViewMode('tree')}
                  className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 font-medium transition cursor-pointer ${
                    viewMode === 'tree'
                      ? 'bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 border border-cyan-500/30'
                      : 'text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200 border border-transparent'
                  }`}
                >
                  <ListTree className="h-3.5 w-3.5" />
                  Tree
                </button>
                <button
                  type="button"
                  onClick={() => setViewMode('raw')}
                  className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 font-medium transition cursor-pointer ${
                    viewMode === 'raw'
                      ? 'bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 border border-cyan-500/30'
                      : 'text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200 border border-transparent'
                  }`}
                >
                  <Code2 className="h-3.5 w-3.5" />
                  Raw
                </button>
              </>
            )}

            {inspection.isNested && viewMode === 'tree' && (
              <div className="ml-2 flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => setExpandAllSignal((s) => (s && s > 0 ? s + 1 : 1))}
                  className="rounded-md border border-slate-200 dark:border-white/10 px-2 py-0.5 text-[11px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                >
                  Expand all
                </button>
                <button
                  type="button"
                  onClick={() => setExpandAllSignal((s) => (s && s < 0 ? s - 1 : -1))}
                  className="rounded-md border border-slate-200 dark:border-white/10 px-2 py-0.5 text-[11px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                >
                  Collapse all
                </button>
              </div>
            )}
          </div>

          <div className="flex items-center gap-1.5">
            {onCopyColumnSqlIn && (
              <button
                type="button"
                onClick={() => onCopyColumnSqlIn(cell.colIndex)}
                title="Copy distinct values from this column as a SQL IN list"
                className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-black/30 px-2.5 py-1 text-[11px] font-medium text-slate-700 dark:text-slate-200 hover:border-cyan-400 cursor-pointer"
              >
                <FileCode2 className="h-3.5 w-3.5" />
                Copy SQL IN
              </button>
            )}
            <button
              type="button"
              onClick={() => copyText(prettyRaw, 'full')}
              className="inline-flex items-center gap-1 rounded-lg border border-cyan-500/30 bg-cyan-500/10 hover:bg-cyan-500/20 px-2.5 py-1 text-[11px] font-semibold text-cyan-700 dark:text-cyan-300 cursor-pointer"
            >
              {copiedKey === 'full' ? (
                <Check className="h-3.5 w-3.5 text-emerald-500" />
              ) : (
                <Copy className="h-3.5 w-3.5" />
              )}
              {copiedKey === 'full' ? 'Copied' : 'Copy value'}
            </button>
          </div>
        </div>

        {/* Drawer Body */}
        <div className="flex-1 overflow-auto p-4">
          {inspection.isNested && viewMode === 'tree' ? (
            <TreeNode
              value={inspection.parsed}
              path="$"
              depth={0}
              expandAllSignal={expandAllSignal}
              copiedKey={copiedKey}
              onCopy={copyText}
            />
          ) : (
            <pre className="font-mono text-xs leading-relaxed text-slate-800 dark:text-slate-200 whitespace-pre-wrap break-all">
              {prettyRaw}
            </pre>
          )}
        </div>
      </aside>
    </div>
  );
}
