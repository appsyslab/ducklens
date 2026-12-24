export const INSTANT_RUN_DEBOUNCE_MS = 400;
export const INSTANT_RUN_MAX_PREVIEW_ROWS = 1000;

const FORBIDDEN_INSTANT_RUN_RE =
  /\b(INSERT|UPDATE|DELETE|DROP|CREATE|ALTER|TRUNCATE|REPLACE|MERGE|ATTACH|DETACH|COPY|EXPORT|IMPORT|PRAGMA|SET|RESET|LOAD|INSTALL|CALL|CHECKPOINT|VACUUM)\b/i;

/**
 * Replaces SQL comments and single-quoted string literals with spaces while
 * preserving approximate structure so keyword/semicolon checks stay accurate.
 */
export function stripSqlCommentsAndStrings(sql: string): string {
  let out = '';
  let i = 0;
  while (i < sql.length) {
    const ch = sql[i];
    const next = sql[i + 1];

    // Single-line comment
    if (ch === '-' && next === '-') {
      while (i < sql.length && sql[i] !== '\n') i += 1;
      out += ' ';
      continue;
    }

    // Block comment
    if (ch === '/' && next === '*') {
      i += 2;
      while (i < sql.length && !(sql[i] === '*' && sql[i + 1] === '/')) i += 1;
      i += 2;
      out += ' ';
      continue;
    }

    // Single-quoted string literal (handles '' escapes)
    if (ch === "'") {
      i += 1;
      while (i < sql.length) {
        if (sql[i] === "'" && sql[i + 1] === "'") {
          i += 2;
          continue;
        }
        if (sql[i] === "'") {
          i += 1;
          break;
        }
        i += 1;
      }
      out += ' ';
      continue;
    }

    out += ch;
    i += 1;
  }
  return out;
}

/**
 * Returns true only when `sql` is a single read-only SELECT or WITH statement
 * free of mutating/DDL/side-effect keywords.
 */
export function isSafeInstantRunQuery(sql: string): boolean {
  const cleaned = stripSqlCommentsAndStrings(sql).trim();
  if (!cleaned) return false;

  // Strip a single trailing semicolon, then reject any remaining semicolons (multi-statement).
  const withoutTrailingSemi = cleaned.replace(/;\s*$/, '').trim();
  if (!withoutTrailingSemi || withoutTrailingSemi.includes(';')) {
    return false;
  }

  if (!/^(SELECT|WITH)\b/i.test(withoutTrailingSemi)) {
    return false;
  }

  if (FORBIDDEN_INSTANT_RUN_RE.test(withoutTrailingSemi)) {
    return false;
  }

  return true;
}

/**
 * Checks whether the outermost query already specifies a LIMIT clause
 * (ignoring LIMIT clauses nested inside parentheses/subqueries).
 */
export function hasExplicitLimit(sql: string): boolean {
  const cleaned = stripSqlCommentsAndStrings(sql).replace(/;\s*$/, '').trim();
  let depth = 0;
  let topLevel = '';
  for (let i = 0; i < cleaned.length; i += 1) {
    const ch = cleaned[i];
    if (ch === '(') {
      depth += 1;
      topLevel += ' ';
    } else if (ch === ')') {
      depth = Math.max(0, depth - 1);
      topLevel += ' ';
    } else if (depth === 0) {
      topLevel += ch;
    } else {
      topLevel += ' ';
    }
  }
  return /\bLIMIT\s+(\d+|ALL)\b/i.test(topLevel);
}

/**
 * Returns a preview-safe query string bounded by LIMIT for Instant Run.
 * Existing top-level LIMIT clauses are preserved; otherwise a clamped LIMIT is appended.
 */
export function clampQueryForInstantRun(
  sql: string,
  maxRows = INSTANT_RUN_MAX_PREVIEW_ROWS,
): string {
  const trimmed = sql.trim().replace(/;\s*$/, '').trim();
  if (!trimmed) return '';
  if (hasExplicitLimit(trimmed)) {
    return trimmed;
  }
  const safeLimit = Math.max(1, Math.min(Math.floor(maxRows), INSTANT_RUN_MAX_PREVIEW_ROWS));
  return `${trimmed}\nLIMIT ${safeLimit}`;
}
