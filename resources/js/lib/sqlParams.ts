import type { QueryParam } from '../types';

export type SqlParamType = QueryParam['type'];

export const SQL_PARAM_TYPES: SqlParamType[] = [
  'string',
  'number',
  'boolean',
  'date',
  'identifier',
];

export interface ParsedSqlPlaceholder {
  name: string;
  type: SqlParamType;
  explicitType: boolean;
  defaultValue: string;
  hasDefault: boolean;
}

export interface SqlSnippet {
  id: string;
  title: string;
  description: string;
  category: 'Templates' | 'Workspace Tables' | 'Analytics';
  sql: string;
}

export const BUILTIN_SQL_SNIPPETS: SqlSnippet[] = [
  {
    id: 'param-filter',
    title: 'Parameterized Filter',
    description: 'Filter rows with string and numeric template variables.',
    category: 'Templates',
    sql: `SELECT *
FROM {{table_name|identifier:demo_sales}}
WHERE {{column_name|identifier:amount}} >= {{min_amount|number:100}}
LIMIT {{row_limit|number:50}};`,
  },
  {
    id: 'date-range-agg',
    title: 'Date Range Summary',
    description: 'Group rows between two ISO date parameters.',
    category: 'Templates',
    sql: `SELECT
  {{group_col|identifier:category}} AS bucket,
  COUNT(*) AS row_count,
  SUM({{metric_col|identifier:amount}}) AS total_value
FROM {{table_name|identifier:demo_sales}}
WHERE {{date_col|identifier:order_date}} BETWEEN {{start_date|date:2026-01-01}} AND {{end_date|date:2026-12-31}}
GROUP BY 1
ORDER BY total_value DESC;`,
  },
  {
    id: 'create-ws-table',
    title: 'Create Persistent Table',
    description: 'Save query output into a persistent workspace table.',
    category: 'Workspace Tables',
    sql: `CREATE OR REPLACE TABLE {{target_table|identifier:summary_snapshot}} AS
SELECT *
FROM {{source_table|identifier:demo_sales}}
LIMIT {{row_limit|number:1000}};`,
  },
  {
    id: 'top-n-window',
    title: 'Top-N Per Group',
    description: 'Rank rows inside each group with QUALIFY.',
    category: 'Analytics',
    sql: `SELECT *
FROM {{table_name|identifier:demo_sales}}
QUALIFY ROW_NUMBER() OVER (
  PARTITION BY {{group_col|identifier:category}}
  ORDER BY {{metric_col|identifier:amount}} DESC
) <= {{top_n|number:5}};`,
  },
  {
    id: 'summarize-query',
    title: 'Column Profile (SUMMARIZE)',
    description: 'Compute min, max, quantiles, and null rates.',
    category: 'Analytics',
    sql: `SUMMARIZE
SELECT *
FROM {{table_name|identifier:demo_sales}};`,
  },
];

const PARAM_NAME_RE = /^[a-zA-Z_][a-zA-Z0-9_]{0,63}$/;
const PARAM_NUMBER_RE = /^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/;
const PARAM_DATE_RE =
  /^\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:?\d{2})?)?$/;

function isValidParamType(raw: string): raw is SqlParamType {
  return (
    raw === 'string' ||
    raw === 'number' ||
    raw === 'boolean' ||
    raw === 'date' ||
    raw === 'identifier'
  );
}

function parsePlaceholderInner(inner: string): ParsedSqlPlaceholder | null {
  const trimmed = inner.trim();
  if (!trimmed) return null;

  const colonIdx = trimmed.indexOf(':');
  const head = (colonIdx >= 0 ? trimmed.slice(0, colonIdx) : trimmed).trim();
  const defaultValue = colonIdx >= 0 ? trimmed.slice(colonIdx + 1).trim() : '';
  const hasDefault = colonIdx >= 0;

  const pipeIdx = head.indexOf('|');
  const name = (pipeIdx >= 0 ? head.slice(0, pipeIdx) : head).trim();
  const rawType = pipeIdx >= 0 ? head.slice(pipeIdx + 1).trim().toLowerCase() : '';

  if (!PARAM_NAME_RE.test(name)) return null;
  if (rawType && !isValidParamType(rawType)) return null;

  return {
    name,
    type: rawType && isValidParamType(rawType) ? rawType : 'string',
    explicitType: rawType !== '',
    defaultValue,
    hasDefault,
  };
}

interface RawToken {
  start: number;
  end: number;
  placeholder: ParsedSqlPlaceholder;
}

function scanPlaceholders(rawSQL: string): RawToken[] {
  if (!rawSQL.includes('{{')) return [];

  const tokens: RawToken[] = [];
  const n = rawSQL.length;
  let i = 0;

  while (i < n) {
    // Skip single-quoted SQL literals (with '' escape)
    if (rawSQL[i] === "'") {
      i++;
      while (i < n) {
        if (rawSQL[i] === "'") {
          if (i + 1 < n && rawSQL[i + 1] === "'") {
            i += 2;
            continue;
          }
          i++;
          break;
        }
        i++;
      }
      continue;
    }

    // Skip -- single-line comments
    if (rawSQL[i] === '-' && i + 1 < n && rawSQL[i + 1] === '-') {
      i += 2;
      while (i < n && rawSQL[i] !== '\n') i++;
      continue;
    }

    // Skip /* ... */ block comments
    if (rawSQL[i] === '/' && i + 1 < n && rawSQL[i + 1] === '*') {
      i += 2;
      let depth = 1;
      while (i < n && depth > 0) {
        if (rawSQL[i] === '/' && i + 1 < n && rawSQL[i + 1] === '*') {
          depth++;
          i += 2;
          continue;
        }
        if (rawSQL[i] === '*' && i + 1 < n && rawSQL[i + 1] === '/') {
          depth--;
          i += 2;
          continue;
        }
        i++;
      }
      continue;
    }

    // Parse {{ ... }}
    if (rawSQL[i] === '{' && i + 1 < n && rawSQL[i + 1] === '{') {
      const closeIdx = rawSQL.indexOf('}}', i + 2);
      if (closeIdx < 0) break;
      const parsed = parsePlaceholderInner(rawSQL.slice(i + 2, closeIdx));
      if (parsed) {
        tokens.push({ start: i, end: closeIdx + 2, placeholder: parsed });
      }
      i = closeIdx + 2;
      continue;
    }

    i++;
  }

  return tokens;
}

export function parseSqlParams(rawSQL: string): ParsedSqlPlaceholder[] {
  const seen = new Set<string>();
  const out: ParsedSqlPlaceholder[] = [];
  for (const tok of scanPlaceholders(rawSQL)) {
    if (seen.has(tok.placeholder.name)) continue;
    seen.add(tok.placeholder.name);
    out.push(tok.placeholder);
  }
  return out;
}

export function syncParamsWithSql(rawSQL: string, existing: QueryParam[]): QueryParam[] {
  const parsed = parseSqlParams(rawSQL);
  if (parsed.length === 0) return [];

  const prevByName = new Map<string, QueryParam>();
  for (const p of existing) {
    prevByName.set(p.name, p);
  }

  return parsed.map((ph) => {
    const prev = prevByName.get(ph.name);
    const type: SqlParamType = ph.explicitType
      ? ph.type
      : prev?.type && isValidParamType(prev.type)
        ? prev.type
        : ph.type;
    const defaultVal = ph.hasDefault ? ph.defaultValue : (prev?.default ?? '');
    const value = prev?.value ?? '';
    return {
      name: ph.name,
      type,
      value,
      default: defaultVal || undefined,
    };
  });
}

export function parseStoredParams(raw: string | undefined | null): QueryParam[] {
  if (!raw || !raw.trim()) return [];
  try {
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((item): item is QueryParam => Boolean(item && typeof item.name === 'string'))
      .map((item) => ({
        name: item.name,
        type: isValidParamType(String(item.type)) ? item.type : 'string',
        value: typeof item.value === 'string' ? item.value : '',
        default: typeof item.default === 'string' ? item.default : undefined,
      }));
  } catch {
    return [];
  }
}

function formatPreviewValue(
  name: string,
  paramType: SqlParamType,
  raw: string,
): { sql?: string; error?: string } {
  switch (paramType) {
    case 'string':
      return { sql: `'${raw.replaceAll("'", "''")}'` };
    case 'number': {
      const trimmed = raw.trim();
      if (!PARAM_NUMBER_RE.test(trimmed) || !Number.isFinite(Number(trimmed))) {
        return { error: `Parameter "${name}" must be a valid number.` };
      }
      return { sql: trimmed };
    }
    case 'boolean': {
      const lower = raw.trim().toLowerCase();
      if (lower !== 'true' && lower !== 'false') {
        return { error: `Parameter "${name}" must be true or false.` };
      }
      return { sql: lower.toUpperCase() };
    }
    case 'date': {
      const trimmed = raw.trim();
      if (!PARAM_DATE_RE.test(trimmed)) {
        return { error: `Parameter "${name}" must use YYYY-MM-DD format.` };
      }
      return { sql: `'${trimmed.replaceAll("'", "''")}'` };
    }
    case 'identifier': {
      const trimmed = raw.trim();
      const parts = trimmed.split('.');
      if (!trimmed || parts.some((p) => !PARAM_NAME_RE.test(p))) {
        return { error: `Parameter "${name}" must be a valid SQL identifier.` };
      }
      return { sql: parts.map((p) => `"${p.replaceAll('"', '""')}"`).join('.') };
    }
  }
}

export function previewResolvedSql(
  rawSQL: string,
  params: QueryParam[],
): { resolved: string; missing: string[]; error: string | null } {
  const tokens = scanPlaceholders(rawSQL);
  if (tokens.length === 0) {
    return { resolved: rawSQL, missing: [], error: null };
  }

  const byName = new Map<string, QueryParam>();
  for (const p of params) {
    byName.set(p.name, p);
  }

  const missing: string[] = [];
  let firstError: string | null = null;
  let cursor = 0;
  let out = '';

  for (const tok of tokens) {
    out += rawSQL.slice(cursor, tok.start);
    const ph = tok.placeholder;
    const supplied = byName.get(ph.name);
    const paramType: SqlParamType = ph.explicitType
      ? ph.type
      : supplied?.type && isValidParamType(supplied.type)
        ? supplied.type
        : ph.type;

    let effectiveVal: string | null = null;
    if (supplied && supplied.value !== '') {
      effectiveVal = supplied.value;
    } else if (supplied && supplied.default && supplied.default !== '') {
      effectiveVal = supplied.default;
    } else if (ph.hasDefault) {
      effectiveVal = ph.defaultValue;
    }

    if (effectiveVal === null) {
      if (!missing.includes(ph.name)) missing.push(ph.name);
      out += rawSQL.slice(tok.start, tok.end);
    } else {
      const formatted = formatPreviewValue(ph.name, paramType, effectiveVal);
      if (formatted.error) {
        if (!firstError) firstError = formatted.error;
        out += rawSQL.slice(tok.start, tok.end);
      } else {
        out += formatted.sql ?? '';
      }
    }

    cursor = tok.end;
  }

  out += rawSQL.slice(cursor);
  return { resolved: out, missing, error: firstError };
}

export function isDdlStatement(rawSQL: string): boolean {
  const withoutComments = rawSQL
    .replace(/--[^\n]*/g, ' ')
    .replace(/\/\*[\s\S]*?\*\//g, ' ');
  return /\b(CREATE|DROP|ALTER)\s+(OR\s+REPLACE\s+)?(TEMP\s+|TEMPORARY\s+)?(TABLE|VIEW|SCHEMA)\b/i.test(
    withoutComments,
  );
}
