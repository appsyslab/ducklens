import { useMemo, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Check,
  Columns3,
  Copy,
  Search,
  Sparkles,
  X,
} from 'lucide-react';
import type { ColumnInfo } from '../types';

interface DataGridProps {
  columns: ColumnInfo[];
  rows: unknown[][];
  emptyMessage?: string;
}

function formatCell(val: unknown): { display: string; isNull: boolean; isNumber: boolean } {
  if (val === null || val === undefined) {
    return { display: 'NULL', isNull: true, isNumber: false };
  }
  if (typeof val === 'number') {
    return { display: String(val), isNull: false, isNumber: true };
  }
  if (typeof val === 'boolean') {
    return { display: val ? 'true' : 'false', isNull: false, isNumber: false };
  }
  if (typeof val === 'object') {
    return { display: JSON.stringify(val), isNull: false, isNumber: false };
  }
  return { display: String(val), isNull: false, isNumber: false };
}

export default function DataGrid({ columns, rows, emptyMessage }: DataGridProps) {
  const [selectedCell, setSelectedCell] = useState<{ column: string; value: string } | null>(null);
  const [copied, setCopied] = useState(false);
  const [filterText, setFilterText] = useState('');
  const [sortCol, setSortCol] = useState<number | null>(null);
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('asc');
  const [hiddenCols, setHiddenCols] = useState<Record<string, boolean>>({});
  const [showColMenu, setShowColMenu] = useState(false);

  const visibleCols = useMemo(
    () =>
      columns
        .map((col, idx) => ({ col, idx }))
        .filter(({ col }) => !hiddenCols[col.name]),
    [columns, hiddenCols],
  );

  const processedRows = useMemo(() => {
    const q = filterText.trim().toLowerCase();
    let list = q
      ? rows.filter((row) =>
          visibleCols.some(({ idx }) => {
            const v = row[idx];
            if (v === null || v === undefined) return false;
            return String(v).toLowerCase().includes(q);
          }),
        )
      : rows;

    if (sortCol !== null && sortCol < columns.length) {
      const colIdx = sortCol;
      list = [...list].sort((a, b) => {
        const va = a[colIdx];
        const vb = b[colIdx];
        if (va === vb) return 0;
        if (va === null || va === undefined) return 1;
        if (vb === null || vb === undefined) return -1;
        if (typeof va === 'number' && typeof vb === 'number') {
          return sortDir === 'asc' ? va - vb : vb - va;
        }
        const cmp = String(va).localeCompare(String(vb), undefined, { numeric: true });
        return sortDir === 'asc' ? cmp : -cmp;
      });
    }

    return list;
  }, [rows, filterText, sortCol, sortDir, visibleCols, columns.length]);

  if (columns.length === 0) {
    return (
      <div className="flex h-full flex-col items-center justify-center p-10 text-center">
        <div className="h-11 w-11 rounded-2xl border border-cyan-500/20 bg-cyan-500/10 flex items-center justify-center text-cyan-400 mb-3">
          <Sparkles className="h-5 w-5" />
        </div>
        <p className="text-sm font-medium text-slate-600 dark:text-slate-300">
          {emptyMessage ?? 'No results to display.'}
        </p>
      </div>
    );
  }

  function toggleSort(idx: number) {
    if (sortCol !== idx) {
      setSortCol(idx);
      setSortDir('asc');
    } else if (sortDir === 'asc') {
      setSortDir('desc');
    } else {
      setSortCol(null);
    }
  }

  function copyValue(text: string) {
    navigator.clipboard.writeText(text).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  }

  return (
    <div className="relative flex h-full flex-col">
      {/* Quick Filter & Column Visibility Bar */}
      <div className="flex items-center justify-between gap-2 border-b border-slate-200/70 dark:border-white/[0.06] bg-slate-50/60 dark:bg-white/[0.015] px-3 py-1.5 text-xs">
        <div className="relative flex-1 max-w-xs">
          <Search className="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            value={filterText}
            onChange={(e) => setFilterText(e.target.value)}
            placeholder="Filter rows..."
            className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-black/30 pl-8 pr-7 py-1 text-xs text-slate-800 dark:text-slate-200 placeholder:text-slate-400 focus:outline-none focus:border-cyan-400"
          />
          {filterText && (
            <button
              type="button"
              onClick={() => setFilterText('')}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-200 cursor-pointer"
            >
              <X className="h-3 w-3" />
            </button>
          )}
        </div>

        <div className="flex items-center gap-2 relative">
          <span className="font-mono text-[10px] text-slate-400">
            {processedRows.length === rows.length
              ? `${rows.length} rows`
              : `${processedRows.length} / ${rows.length} rows`}
          </span>

          <button
            type="button"
            onClick={() => setShowColMenu((v) => !v)}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-black/30 px-2 py-1 text-[11px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
          >
            <Columns3 className="h-3 w-3" />
            Columns ({visibleCols.length}/{columns.length})
          </button>

          {showColMenu && (
            <div className="absolute right-0 top-8 z-30 w-56 max-h-64 overflow-auto rounded-xl border border-slate-200 dark:border-cyan-500/20 glass-panel p-2 shadow-2xl space-y-1">
              {columns.map((c) => (
                <label
                  key={c.name}
                  className="flex items-center gap-2 rounded-md px-2 py-1 text-xs hover:bg-white/10 cursor-pointer"
                >
                  <input
                    type="checkbox"
                    checked={!hiddenCols[c.name]}
                    onChange={() =>
                      setHiddenCols((prev) => ({ ...prev, [c.name]: !prev[c.name] }))
                    }
                  />
                  <span className="truncate font-mono text-[11px]">{c.name}</span>
                </label>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Scrollable Table */}
      <div className="flex-1 overflow-auto">
        <table className="w-full border-collapse text-left text-xs">
          <thead className="sticky top-0 z-10 bg-slate-100/95 dark:bg-[#0b1121]/95 backdrop-blur-md border-b border-slate-200 dark:border-white/10">
            <tr>
              <th className="w-11 px-3 py-2.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-400 dark:text-slate-500 border-r border-slate-200/80 dark:border-white/[0.06]">
                #
              </th>
              {visibleCols.map(({ col, idx }) => (
                <th
                  key={col.name}
                  onClick={() => toggleSort(idx)}
                  className="px-3.5 py-2.5 font-medium text-slate-800 dark:text-slate-100 border-r border-slate-200/80 dark:border-white/[0.06] whitespace-nowrap cursor-pointer select-none hover:bg-cyan-500/10 transition"
                >
                  <div className="flex items-center gap-2">
                    <span className="font-mono font-semibold">{col.name}</span>
                    {col.type && (
                      <span className="rounded-md bg-cyan-500/10 border border-cyan-500/20 px-1.5 py-0.5 font-mono text-[10px] font-medium text-cyan-700 dark:text-cyan-300">
                        {col.type}
                      </span>
                    )}
                    {sortCol === idx ? (
                      sortDir === 'asc' ? (
                        <ArrowUp className="h-3 w-3 text-cyan-400" />
                      ) : (
                        <ArrowDown className="h-3 w-3 text-cyan-400" />
                      )
                    ) : (
                      <ArrowUpDown className="h-3 w-3 text-slate-400/40" />
                    )}
                  </div>
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-200/60 dark:divide-white/[0.05]">
            {processedRows.length === 0 ? (
              <tr>
                <td
                  colSpan={visibleCols.length + 1}
                  className="px-4 py-10 text-center text-slate-500 dark:text-slate-400"
                >
                  {rows.length === 0 ? 'Query returned 0 rows.' : 'No rows match your filter.'}
                </td>
              </tr>
            ) : (
              processedRows.map((row, rIdx) => (
                <tr
                  key={rIdx}
                  className="hover:bg-cyan-500/[0.06] dark:hover:bg-cyan-400/[0.06] transition-colors"
                >
                  <td className="px-3 py-2 font-mono text-[11px] text-slate-400 dark:text-slate-500 border-r border-slate-200/60 dark:border-white/[0.05] select-none">
                    {rIdx + 1}
                  </td>
                  {visibleCols.map(({ col, idx }) => {
                    const { display, isNull, isNumber } = formatCell(row[idx]);
                    return (
                      <td
                        key={col.name}
                        onClick={() =>
                          setSelectedCell({
                            column: col.name,
                            value: display,
                          })
                        }
                        title={display}
                        className={`px-3.5 py-2 font-mono border-r border-slate-200/60 dark:border-white/[0.05] max-w-xs truncate cursor-pointer ${
                          isNumber ? 'text-right tabular-nums' : ''
                        }`}
                      >
                        {isNull ? (
                          <span className="inline-block rounded border border-slate-300/60 dark:border-white/10 bg-slate-100 dark:bg-white/[0.04] px-1.5 py-0.5 text-[10px] italic text-slate-400 dark:text-slate-500">
                            NULL
                          </span>
                        ) : (
                          <span
                            className={
                              isNumber
                                ? 'text-amber-700 dark:text-amber-300'
                                : 'text-slate-800 dark:text-slate-200'
                            }
                          >
                            {display}
                          </span>
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {selectedCell && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4"
          onClick={() => setSelectedCell(null)}
        >
          <div
            className="w-full max-w-lg rounded-2xl border border-slate-200 dark:border-cyan-500/25 glass-panel shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-slate-200 dark:border-white/10 px-4 py-3">
              <span className="font-mono text-xs font-semibold text-cyan-600 dark:text-cyan-300">
                {selectedCell.column}
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => copyValue(selectedCell.value)}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 px-2.5 py-1 text-xs text-slate-600 dark:text-slate-300 hover:bg-white/10 cursor-pointer"
                >
                  {copied ? (
                    <Check className="h-3.5 w-3.5 text-emerald-400" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  {copied ? 'Copied' : 'Copy'}
                </button>
                <button
                  type="button"
                  onClick={() => setSelectedCell(null)}
                  className="rounded-lg p-1 text-slate-400 hover:text-slate-200 cursor-pointer"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
            </div>
            <pre className="max-h-96 overflow-auto p-4 font-mono text-xs text-slate-800 dark:text-slate-200 whitespace-pre-wrap break-all">
              {selectedCell.value}
            </pre>
          </div>
        </div>
      )}
    </div>
  );
}
