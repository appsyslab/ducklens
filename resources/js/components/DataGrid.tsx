import { memo, useCallback, useDeferredValue, useEffect, useMemo, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Check,
  Columns3,
  Copy,
  FileCode2,
  Search,
  Sparkles,
  X,
} from 'lucide-react';
import { useVirtualGrid } from '../hooks/useVirtualGrid';
import {
  MAX_EXPORT_ROWS,
  formatAsMarkdownTable,
  formatAsSqlInList,
  stringifyCellValue,
} from '../lib/gridExport';
import type { ColumnInfo } from '../types';
import CellInspectorDrawer, {
  inspectCellValue,
  type InspectedCell,
} from './CellInspectorDrawer';

interface DataGridProps {
  columns: ColumnInfo[];
  rows: unknown[][];
  emptyMessage?: string;
}

const ROW_HEIGHT = 34;
const HEADER_HEIGHT = 38;
const ROW_NUM_WIDTH = 64;
const MIN_COL_WIDTH = 148;
const MAX_COL_WIDTH = 320;

function estimateColumnWidth(col: ColumnInfo, colIdx: number, rows: unknown[][]): number {
  const headerChars = col.name.length + (col.type ? Math.min(col.type.length, 18) + 3 : 0);
  let maxChars = Math.max(12, headerChars);

  const sampleCount = Math.min(rows.length, 40);
  for (let r = 0; r < sampleCount; r++) {
    const val = rows[r]?.[colIdx];
    if (val === null || val === undefined) continue;
    const len =
      typeof val === 'object'
        ? 26
        : typeof val === 'string'
          ? Math.min(val.length, 38)
          : String(val).length;
    if (len > maxChars) {
      maxChars = len;
    }
  }

  return Math.max(MIN_COL_WIDTH, Math.min(MAX_COL_WIDTH, maxChars * 8 + 44));
}

function fastCompare(a: unknown, b: unknown, dir: 'asc' | 'desc'): number {
  if (a === b) return 0;
  if (a === null || a === undefined) return 1;
  if (b === null || b === undefined) return -1;

  let cmp = 0;
  if (typeof a === 'number' && typeof b === 'number') {
    if (Number.isNaN(a) && Number.isNaN(b)) return 0;
    if (Number.isNaN(a)) return 1;
    if (Number.isNaN(b)) return -1;
    cmp = a < b ? -1 : a > b ? 1 : 0;
  } else if (typeof a === 'boolean' && typeof b === 'boolean') {
    cmp = a === b ? 0 : a ? 1 : -1;
  } else {
    const sa = typeof a === 'string' ? a : stringifyCellValue(a);
    const sb = typeof b === 'string' ? b : stringifyCellValue(b);
    cmp = sa < sb ? -1 : sa > sb ? 1 : 0;
  }

  return dir === 'asc' ? cmp : -cmp;
}

function DataGrid({ columns, rows, emptyMessage }: DataGridProps) {
  const [selectedCell, setSelectedCell] = useState<InspectedCell | null>(null);
  const [filterText, setFilterText] = useState('');
  const deferredFilter = useDeferredValue(filterText);
  const [sortCol, setSortCol] = useState<number | null>(null);
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('asc');
  const [hiddenCols, setHiddenCols] = useState<Record<string, boolean>>({});
  const [showColMenu, setShowColMenu] = useState(false);
  const [copyNotice, setCopyNotice] = useState<string | null>(null);

  const visibleCols = useMemo(
    () =>
      columns
        .map((col, idx) => ({ col, idx }))
        .filter(({ col }) => !hiddenCols[col.name]),
    [columns, hiddenCols],
  );

  const columnWidths = useMemo(
    () => visibleCols.map(({ col, idx }) => estimateColumnWidth(col, idx, rows)),
    [visibleCols, rows],
  );

  const processedRows = useMemo(() => {
    const q = deferredFilter.trim().toLowerCase();
    let list = rows;

    if (q) {
      const colIndices = visibleCols.map((c) => c.idx);
      const filtered: unknown[][] = [];
      for (let r = 0; r < rows.length; r++) {
        const row = rows[r];
        let matched = false;
        for (let c = 0; c < colIndices.length; c++) {
          const v = row[colIndices[c]];
          if (v === null || v === undefined) continue;
          const text = typeof v === 'string' ? v : stringifyCellValue(v);
          if (text.toLowerCase().includes(q)) {
            matched = true;
            break;
          }
        }
        if (matched) {
          filtered.push(row);
        }
      }
      list = filtered;
    }

    if (sortCol !== null && sortCol < columns.length) {
      const colIdx = sortCol;
      const dir = sortDir;
      list = [...list].sort((a, b) => fastCompare(a[colIdx], b[colIdx], dir));
    }

    return list;
  }, [rows, deferredFilter, sortCol, sortDir, visibleCols, columns.length]);

  const grid = useVirtualGrid({
    rowCount: processedRows.length,
    columnWidths,
    rowHeight: ROW_HEIGHT,
    pinnedLeftWidth: ROW_NUM_WIDTH,
    overscanRows: 12,
    overscanCols: 3,
  });

  useEffect(() => {
    setSelectedCell(null);
    setSortCol((prev) => (prev !== null && prev >= columns.length ? null : prev));
    grid.scrollToTop();
  }, [columns, rows, grid.scrollToTop]);

  const flashNotice = useCallback((message: string) => {
    setCopyNotice(message);
    window.setTimeout(() => {
      setCopyNotice((curr) => (curr === message ? null : curr));
    }, 3000);
  }, []);

  const handleCopyMarkdown = useCallback(() => {
    const result = formatAsMarkdownTable(visibleCols, processedRows, MAX_EXPORT_ROWS);
    if (!result.text) return;

    navigator.clipboard.writeText(result.text).then(() => {
      if (result.capped) {
        flashNotice(
          `Copied first ${result.exportedRows.toLocaleString()} of ${result.totalRows.toLocaleString()} rows as Markdown`,
        );
      } else {
        flashNotice(`Copied ${result.exportedRows.toLocaleString()} rows as Markdown`);
      }
    });
  }, [visibleCols, processedRows, flashNotice]);

  const handleCopySqlIn = useCallback(
    (colIndex: number) => {
      const col = columns[colIndex];
      if (!col) return;
      const result = formatAsSqlInList(colIndex, processedRows, col.type, MAX_EXPORT_ROWS);

      navigator.clipboard.writeText(result.text).then(() => {
        if (result.capped) {
          flashNotice(
            `Copied SQL IN for ${col.name} from first ${result.exportedRows.toLocaleString()} of ${result.totalRows.toLocaleString()} rows (${result.distinctCount.toLocaleString()} distinct)`,
          );
        } else if (result.nullCount > 0 && result.distinctCount > 0) {
          flashNotice(
            `Copied ${result.distinctCount.toLocaleString()} distinct values for ${col.name} (NULL omitted)`,
          );
        } else {
          flashNotice(
            `Copied SQL IN for ${col.name} (${result.distinctCount.toLocaleString()} distinct)`,
          );
        }
      });
    },
    [columns, processedRows, flashNotice],
  );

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

  const isFiltering = filterText !== deferredFilter;

  return (
    <div className="relative flex h-full min-h-0 flex-col">
      {/* Quick Filter, Export & Column Visibility Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/70 dark:border-white/[0.06] bg-slate-50/60 dark:bg-white/[0.015] px-3 py-1.5 text-xs shrink-0">
        <div className="relative flex-1 min-w-[180px] max-w-xs">
          <Search className="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            value={filterText}
            onChange={(e) => setFilterText(e.target.value)}
            placeholder="Filter rows..."
            aria-label="Filter rows"
            className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-black/30 pl-8 pr-7 py-1 text-xs text-slate-800 dark:text-slate-200 placeholder:text-slate-400 focus:outline-none focus:border-cyan-400"
          />
          {filterText && (
            <button
              type="button"
              onClick={() => setFilterText('')}
              aria-label="Clear filter"
              className="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-200 cursor-pointer"
            >
              <X className="h-3 w-3" />
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 relative">
          {copyNotice && (
            <span
              role="status"
              aria-live="polite"
              className="inline-flex items-center gap-1 rounded-md border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[10px] text-emerald-700 dark:text-emerald-300"
            >
              <Check className="h-3 w-3 shrink-0" />
              {copyNotice}
            </span>
          )}

          <span className="font-mono text-[10px] text-slate-400 tabular-nums">
            {isFiltering
              ? 'Filtering...'
              : processedRows.length === rows.length
                ? `${rows.length.toLocaleString()} rows`
                : `${processedRows.length.toLocaleString()} / ${rows.length.toLocaleString()} rows`}
          </span>

          <button
            type="button"
            onClick={handleCopyMarkdown}
            disabled={processedRows.length === 0 || visibleCols.length === 0}
            title={`Copy visible rows as Markdown table (max ${MAX_EXPORT_ROWS.toLocaleString()} rows)`}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-black/30 px-2 py-1 text-[11px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 disabled:opacity-40 cursor-pointer"
          >
            <Copy className="h-3 w-3" />
            Copy Markdown
          </button>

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

      {/* 2D Virtualized Grid Viewport */}
      <div
        ref={grid.containerRef}
        onScroll={grid.onScroll}
        className="relative flex-1 min-h-0 overflow-auto text-xs"
        role="grid"
        aria-rowcount={processedRows.length + 1}
        aria-colcount={visibleCols.length + 1}
      >
        <div
          style={{
            width: Math.max(grid.totalWidth, grid.viewportWidth),
            height: HEADER_HEIGHT + Math.max(grid.totalHeight, processedRows.length === 0 ? 120 : 0),
          }}
          className="relative"
        >
          {/* Sticky Header */}
          <div
            role="row"
            style={{
              width: Math.max(grid.totalWidth, grid.viewportWidth),
              height: HEADER_HEIGHT,
            }}
            className="sticky top-0 z-20 flex border-b border-slate-200 dark:border-white/10 bg-slate-100/95 dark:bg-[#0b1121]/95 backdrop-blur-md"
          >
            {/* Pinned Corner Gutter Header */}
            <div
              role="columnheader"
              style={{ width: ROW_NUM_WIDTH, height: HEADER_HEIGHT }}
              className="sticky left-0 z-30 flex shrink-0 items-center px-3 font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-400 dark:text-slate-500 border-r border-slate-200/80 dark:border-white/[0.06] bg-slate-100 dark:bg-[#0b1121]"
            >
              #
            </div>

            {/* Virtualized Column Headers */}
            <div
              style={{ width: grid.totalDataWidth, height: HEADER_HEIGHT }}
              className="relative shrink-0"
            >
              {grid.visibleCols.map((vCol) => {
                const entry = visibleCols[vCol.index];
                if (!entry) return null;
                const { col, idx } = entry;
                const isSorted = sortCol === idx;

                return (
                  <div
                    key={`${col.name}-${idx}`}
                    role="columnheader"
                    aria-sort={
                      isSorted ? (sortDir === 'asc' ? 'ascending' : 'descending') : 'none'
                    }
                    style={{
                      position: 'absolute',
                      left: vCol.left,
                      width: vCol.width,
                      top: 0,
                      height: HEADER_HEIGHT,
                    }}
                    onClick={() => toggleSort(idx)}
                    className="group flex items-center justify-between gap-1.5 px-3 font-medium text-slate-800 dark:text-slate-100 border-r border-slate-200/80 dark:border-white/[0.06] whitespace-nowrap cursor-pointer select-none hover:bg-cyan-500/10 transition"
                  >
                    <div className="flex min-w-0 items-center gap-1.5">
                      <span className="truncate font-mono font-semibold" title={col.name}>
                        {col.name}
                      </span>
                      {col.type && (
                        <span
                          title={col.type}
                          className="max-w-[92px] truncate rounded-md bg-cyan-500/10 border border-cyan-500/20 px-1.5 py-0.5 font-mono text-[10px] font-medium text-cyan-700 dark:text-cyan-300"
                        >
                          {col.type}
                        </span>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center gap-1">
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          handleCopySqlIn(idx);
                        }}
                        title={`Copy ${col.name} as SQL IN list (max ${MAX_EXPORT_ROWS.toLocaleString()} rows)`}
                        aria-label={`Copy ${col.name} as SQL IN list`}
                        className="rounded p-0.5 text-slate-400 opacity-0 group-hover:opacity-100 focus:opacity-100 hover:bg-cyan-500/20 hover:text-cyan-600 dark:hover:text-cyan-300 transition cursor-pointer"
                      >
                        <FileCode2 className="h-3 w-3" />
                      </button>

                      {isSorted ? (
                        sortDir === 'asc' ? (
                          <ArrowUp className="h-3 w-3 text-cyan-400" />
                        ) : (
                          <ArrowDown className="h-3 w-3 text-cyan-400" />
                        )
                      ) : (
                        <ArrowUpDown className="h-3 w-3 text-slate-400/40" />
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          {/* Virtualized Rows Body */}
          {processedRows.length === 0 ? (
            <div className="px-4 py-10 text-center text-slate-500 dark:text-slate-400">
              {rows.length === 0 ? 'Query returned 0 rows.' : 'No rows match the current filter.'}
            </div>
          ) : (
            <div
              style={{
                width: Math.max(grid.totalWidth, grid.viewportWidth),
                height: grid.totalHeight,
              }}
              className="relative"
            >
              {grid.visibleRows.map((vRow) => {
                const row = processedRows[vRow.index];
                if (!row) return null;

                return (
                  <div
                    key={vRow.index}
                    role="row"
                    aria-rowindex={vRow.index + 2}
                    style={{
                      position: 'absolute',
                      top: vRow.top,
                      left: 0,
                      width: Math.max(grid.totalWidth, grid.viewportWidth),
                      height: ROW_HEIGHT,
                    }}
                    className="flex border-b border-slate-200/60 dark:border-white/[0.05] hover:bg-cyan-500/[0.06] dark:hover:bg-cyan-400/[0.06] transition-colors"
                  >
                    {/* Pinned Row-Number Gutter */}
                    <div
                      role="rowheader"
                      style={{ width: ROW_NUM_WIDTH, height: ROW_HEIGHT }}
                      className="sticky left-0 z-10 flex shrink-0 items-center px-3 font-mono text-[11px] tabular-nums text-slate-400 dark:text-slate-500 border-r border-slate-200/60 dark:border-white/[0.05] bg-slate-50/95 dark:bg-[#0b1121]/95 select-none"
                    >
                      {vRow.index + 1}
                    </div>

                    {/* Virtualized Data Cells */}
                    <div
                      style={{ width: grid.totalDataWidth, height: ROW_HEIGHT }}
                      className="relative shrink-0"
                    >
                      {grid.visibleCols.map((vCol) => {
                        const entry = visibleCols[vCol.index];
                        if (!entry) return null;
                        const { col, idx } = entry;
                        const rawVal = row[idx];
                        const inspection = inspectCellValue(rawVal, col.type);
                        const isNumber = !inspection.isNested && typeof rawVal === 'number';
                        const isNull = inspection.kind === 'null';

                        return (
                          <div
                            key={`${col.name}-${idx}`}
                            role="gridcell"
                            style={{
                              position: 'absolute',
                              left: vCol.left,
                              width: vCol.width,
                              top: 0,
                              height: ROW_HEIGHT,
                            }}
                            onClick={() =>
                              setSelectedCell({
                                rowIndex: vRow.index,
                                colIndex: idx,
                                columnName: col.name,
                                columnType: col.type,
                                value: rawVal,
                              })
                            }
                            title={inspection.preview}
                            className={`flex items-center px-3 font-mono border-r border-slate-200/60 dark:border-white/[0.05] overflow-hidden cursor-pointer ${
                              isNumber ? 'justify-end tabular-nums' : ''
                            }`}
                          >
                            {isNull ? (
                              <span className="inline-block rounded border border-slate-300/60 dark:border-white/10 bg-slate-100 dark:bg-white/[0.04] px-1.5 py-0.5 text-[10px] italic text-slate-400 dark:text-slate-500">
                                NULL
                              </span>
                            ) : inspection.isNested ? (
                              <div className="flex min-w-0 items-center gap-1.5">
                                <span className="shrink-0 rounded border border-indigo-500/30 bg-indigo-500/10 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-700 dark:text-indigo-300">
                                  {Array.isArray(inspection.parsed) ? '[…]' : '{…}'}
                                </span>
                                <span className="truncate text-[11px] text-slate-700 dark:text-slate-300">
                                  {inspection.preview}
                                </span>
                              </div>
                            ) : (
                              <span
                                className={`truncate ${
                                  isNumber
                                    ? 'text-amber-700 dark:text-amber-300'
                                    : 'text-slate-800 dark:text-slate-200'
                                }`}
                              >
                                {inspection.preview}
                              </span>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Slide-Over Nested Cell Inspector Drawer */}
      <CellInspectorDrawer
        cell={selectedCell}
        onClose={() => setSelectedCell(null)}
        onCopyColumnSqlIn={handleCopySqlIn}
      />
    </div>
  );
}

export default memo(DataGrid);
