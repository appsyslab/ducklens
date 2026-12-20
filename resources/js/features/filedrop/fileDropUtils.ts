export type DroppedFileFormat =
  | 'parquet'
  | 'csv'
  | 'json'
  | 'xlsx'
  | 'duckdb'
  | 'sqlite'
  | 'zip';

export const SUPPORTED_DROP_FORMAT_LABELS = [
  '.parquet',
  '.csv',
  '.json',
  '.ndjson',
  '.xlsx',
  '.duckdb',
  '.sqlite',
  '.zip',
] as const;

export const FILE_DROP_PREVIEW_LIMIT = 1000;

export const AUTO_SUMMARIZE_STORAGE_KEY = 'ducklens:filedrop:autoSummarize';

export function detectDroppedFormat(fileName: string): DroppedFileFormat | null {
  const lower = fileName.trim().toLowerCase();
  if (!lower) return null;

  if (lower.endsWith('.parquet')) return 'parquet';
  if (lower.endsWith('.csv') || lower.endsWith('.csv.gz') || lower.endsWith('.tsv')) {
    return 'csv';
  }
  if (
    lower.endsWith('.json') ||
    lower.endsWith('.ndjson') ||
    lower.endsWith('.jsonl') ||
    lower.endsWith('.json.gz')
  ) {
    return 'json';
  }
  if (lower.endsWith('.xlsx')) return 'xlsx';
  if (lower.endsWith('.duckdb') || lower.endsWith('.db')) return 'duckdb';
  if (lower.endsWith('.sqlite') || lower.endsWith('.sqlite3')) return 'sqlite';
  if (lower.endsWith('.zip')) return 'zip';

  return null;
}

export function isAttachedDBFormat(format: string | null | undefined): boolean {
  return format === 'duckdb' || format === 'sqlite';
}

export function deriveAliasFromFileName(
  fileName: string,
  existingNames?: ReadonlySet<string>,
): string {
  const trimmed = fileName.trim().replace(/[\\/]+$/, '');
  const base = trimmed.split(/[\\/]/).pop() ?? '';
  const stem = base.replace(
    /\.(metadata\.json|parquet|csv\.gz|csv|tsv|json\.gz|jsonl|ndjson|json|xlsx|duckdb|db|sqlite3|sqlite|zip)$/i,
    '',
  );

  let cleaned = stem
    .replace(/[^a-zA-Z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .toLowerCase();

  if (!cleaned) cleaned = 'dataset';
  if (/^[0-9]/.test(cleaned)) cleaned = `t_${cleaned}`;
  if (cleaned === 'ws') cleaned = 'ws_db';
  cleaned = cleaned.slice(0, 54);

  if (!existingNames || !existingNames.has(cleaned)) {
    return cleaned;
  }

  for (let i = 2; i < 1000; i += 1) {
    const candidate = `${cleaned}_${i}`;
    if (!existingNames.has(candidate)) {
      return candidate;
    }
  }

  return `${cleaned.slice(0, 46)}_${Date.now().toString(36)}`;
}

export function extractDroppedLocalPath(file: File): string | null {
  const maybePath = (file as File & { path?: unknown }).path;
  if (typeof maybePath === 'string' && maybePath.trim().length > 0) {
    return maybePath.trim();
  }
  return null;
}

export function buildPreviewSQL(sourceName: string, limit = FILE_DROP_PREVIEW_LIMIT): string {
  const safeLimit = Math.max(1, Math.min(Math.floor(limit), FILE_DROP_PREVIEW_LIMIT));
  const escaped = sourceName.replace(/"/g, '""');
  return `SELECT *\nFROM "${escaped}"\nLIMIT ${safeLimit};`;
}

export function shouldTriggerSummarize(
  format: string | null | undefined,
  autoSummarize: boolean,
): boolean {
  return Boolean(autoSummarize) && !isAttachedDBFormat(format);
}

export function hasDraggedFiles(dataTransfer: DataTransfer | null | undefined): boolean {
  if (!dataTransfer) return false;
  return Array.from(dataTransfer.types ?? []).includes('Files');
}

export function readStoredAutoSummarize(): boolean {
  if (typeof window === 'undefined') return false;
  try {
    return window.localStorage.getItem(AUTO_SUMMARIZE_STORAGE_KEY) === 'true';
  } catch {
    return false;
  }
}

export function writeStoredAutoSummarize(enabled: boolean): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(AUTO_SUMMARIZE_STORAGE_KEY, enabled ? 'true' : 'false');
  } catch {
    // ignore storage errors
  }
}
