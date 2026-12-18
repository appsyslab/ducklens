import type { AttachedDBTableInfo, DataSource, WorkspaceTableInfo } from '../../types';

export function isAttachedDBSource(src: DataSource): boolean {
  return src.format === 'duckdb' || src.format === 'sqlite';
}

export function isSourceReadOnly(src: DataSource): boolean {
  try {
    const parsed = JSON.parse(src.options_json || '{}') as { read_only?: boolean };
    return parsed.read_only !== false;
  } catch {
    return true;
  }
}

export function buildWorkspaceTableSelectSQL(tbl: WorkspaceTableInfo): string {
  const ref = tbl.schema === 'main' ? `"${tbl.name}"` : `"${tbl.schema}"."${tbl.name}"`;
  return `SELECT *\nFROM ${ref}\nLIMIT 100;`;
}

export function buildAttachedDBTableSelectSQL(
  src: DataSource,
  tbl: AttachedDBTableInfo,
): string {
  const ref =
    tbl.schema && tbl.schema !== 'main'
      ? `"${src.name}"."${tbl.schema}"."${tbl.name}"`
      : `"${src.name}"."${tbl.name}"`;
  return `SELECT *\nFROM ${ref}\nLIMIT 100;`;
}
