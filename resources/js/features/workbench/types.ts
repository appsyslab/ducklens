import type { DataSource, UCConnection } from '../../types';

export type OutputTab =
  | 'results'
  | 'profile'
  | 'sample'
  | 'summarize'
  | 'visualizations'
  | 'notebooks'
  | 'dashboard'
  | 'diff'
  | 'contracts';

export const ROW_LIMIT_PRESETS = [1000, 10000, 50000, 100000] as const;

export type ActiveTarget =
  | { kind: 'source'; source: DataSource }
  | { kind: 'db_table'; source: DataSource; schema: string; table: string }
  | { kind: 'workspace_table'; schema: string; table: string }
  | { kind: 'uc'; conn: UCConnection; schema: string; table: string }
  | { kind: 'sql' };

export function formatTargetLabel(target: ActiveTarget | null, sqlFallback = ''): string {
  if (!target) return '';
  switch (target.kind) {
    case 'source':
      return target.source.name;
    case 'db_table':
      return target.schema === 'main'
        ? `${target.source.name}.${target.table}`
        : `${target.source.name}.${target.schema}.${target.table}`;
    case 'workspace_table':
      return target.schema === 'main' ? target.table : `${target.schema}.${target.table}`;
    case 'uc':
      return `${target.conn.name}.${target.schema}.${target.table}`;
    case 'sql':
      return sqlFallback;
  }
}
