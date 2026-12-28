// Re-export generated Go-synced API & Inertia page contracts.
// Regenerate with `go generate .` or `npm run types:gen`.
export * from './types.generated';
import type { QueryResult } from './types.generated';

// Client-side SQL scratchpad tab persisted per workspace in localStorage.
export interface SqlTab {
  id: string;
  title: string;
  sql: string;
  updatedAt: number;
}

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

// Optional SaaS/Cloud extension props injected via bootstrap.RegisterSharedProps
// when DuckLens is composed inside an external extension host.
export interface CloudContext {
  org_name?: string;
  plan?: string;
  billing_url?: string;
  team_url?: string;
  storage_banner?: string;
}
