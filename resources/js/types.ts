// Re-export generated Go-synced API & Inertia page contracts.
// Regenerate with `go generate .` or `npm run types:gen`.
export * from './types.generated';
import type { QueryResult } from './types.generated';

// Client-side cell representation serialized into Notebook.cells_json.
export interface NotebookCell {
  id: string;
  type: 'markdown' | 'sql' | 'python';
  source: string;
  exec_count?: number;
  duration_ms?: number;
  stdout?: string;
  stderr?: string;
  error?: string;
  result?: QueryResult | null;
}
