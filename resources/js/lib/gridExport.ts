import type { ColumnInfo } from '../types';

export const MAX_EXPORT_ROWS = 10000;

export interface VisibleColumnEntry {
  col: ColumnInfo;
  idx: number;
}

export interface MarkdownExportResult {
  text: string;
  exportedRows: number;
  totalRows: number;
  capped: boolean;
}

export interface SqlInExportResult {
  text: string;
  exportedRows: number;
  totalRows: number;
  distinctCount: number;
  nullCount: number;
  capped: boolean;
}

export function stringifyCellValue(val: unknown): string {
  if (val === null || val === undefined) {
    return 'NULL';
  }
  if (typeof val === 'string') {
    return val;
  }
  if (typeof val === 'number' || typeof val === 'boolean') {
    return String(val);
  }
  try {
    return JSON.stringify(val);
  } catch {
    return String(val);
  }
}

function escapeMarkdownCell(text: string): string {
  return text
    .replace(/\|/g, '\\|')
    .replace(/\r\n|\r|\n/g, '<br>');
}

export function formatAsMarkdownTable(
  columns: VisibleColumnEntry[],
  rows: unknown[][],
  maxRows = MAX_EXPORT_ROWS,
): MarkdownExportResult {
  const totalRows = rows.length;
  const limit = Math.min(totalRows, maxRows);
  const capped = totalRows > maxRows;

  if (columns.length === 0) {
    return { text: '', exportedRows: 0, totalRows, capped: false };
  }

  const header = `| ${columns.map(({ col }) => escapeMarkdownCell(col.name)).join(' | ')} |`;
  const separator = `| ${columns.map(() => '---').join(' | ')} |`;

  const lines = new Array<string>(limit + 2);
  lines[0] = header;
  lines[1] = separator;

  for (let r = 0; r < limit; r++) {
    const row = rows[r];
    const cells = new Array<string>(columns.length);
    for (let c = 0; c < columns.length; c++) {
      cells[c] = escapeMarkdownCell(stringifyCellValue(row[columns[c].idx]));
    }
    lines[r + 2] = `| ${cells.join(' | ')} |`;
  }

  return {
    text: lines.join('\n'),
    exportedRows: limit,
    totalRows,
    capped,
  };
}

function isNumericSqlType(colType?: string): boolean {
  if (!colType) return false;
  const upper = colType.toUpperCase();
  return (
    upper.includes('INT') ||
    upper.includes('DECIMAL') ||
    upper.includes('NUMERIC') ||
    upper.includes('FLOAT') ||
    upper.includes('DOUBLE') ||
    upper.includes('REAL') ||
    upper.includes('HUGEINT')
  );
}

function formatSqlLiteral(val: unknown, colType?: string): string {
  if (typeof val === 'number') {
    return Number.isFinite(val) ? String(val) : `'${String(val)}'`;
  }
  if (typeof val === 'boolean') {
    return val ? 'TRUE' : 'FALSE';
  }
  if (typeof val === 'string') {
    if (isNumericSqlType(colType) && /^-?\d+(\.\d+)?$/.test(val.trim())) {
      return val.trim();
    }
    return `'${val.replace(/'/g, "''")}'`;
  }
  const serialized = stringifyCellValue(val);
  return `'${serialized.replace(/'/g, "''")}'`;
}

export function formatAsSqlInList(
  colIdx: number,
  rows: unknown[][],
  colType?: string,
  maxRows = MAX_EXPORT_ROWS,
): SqlInExportResult {
  const totalRows = rows.length;
  const limit = Math.min(totalRows, maxRows);
  const capped = totalRows > maxRows;

  const seen = new Set<string>();
  const literals: string[] = [];
  let nullCount = 0;

  for (let r = 0; r < limit; r++) {
    const val = rows[r][colIdx];
    if (val === null || val === undefined) {
      nullCount++;
      continue;
    }
    const lit = formatSqlLiteral(val, colType);
    if (!seen.has(lit)) {
      seen.add(lit);
      literals.push(lit);
    }
  }

  let text: string;
  if (literals.length === 0) {
    text = nullCount > 0 ? 'IS NULL' : 'IN ()';
  } else if (literals.length <= 6) {
    text = `IN (${literals.join(', ')})`;
  } else {
    text = `IN (\n  ${literals.join(',\n  ')}\n)`;
  }

  return {
    text,
    exportedRows: limit,
    totalRows,
    distinctCount: literals.length,
    nullCount,
    capped,
  };
}
