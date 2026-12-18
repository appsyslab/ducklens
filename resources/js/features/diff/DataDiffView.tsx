import { BookmarkPlus, GitCompareArrows, Loader2, Play } from 'lucide-react';
import { memo, useState } from 'react';
import DataGrid from '../../components/DataGrid';
import type {
  DataSource,
  DiffTarget,
  UCConnection,
  UCTableInfo,
  WorkspaceTableInfo,
} from '../../types';
import type { DataDiffController } from './useDataDiff';

export interface DataDiffViewProps {
  diff: DataDiffController;
  sources: DataSource[];
  workspaceTables: WorkspaceTableInfo[];
  ucConnections: UCConnection[];
  ucTables: Record<number, UCTableInfo[]>;
}

const SAMPLE_OPTIONS = [
  { value: 100, label: '100% (Full)' },
  { value: 25, label: '25%' },
  { value: 10, label: '10%' },
  { value: 1, label: '1%' },
] as const;

function TargetPicker({
  label,
  target,
  onChange,
  sources,
  workspaceTables,
  ucConnections,
  ucTables,
}: {
  label: string;
  target: DiffTarget;
  onChange: (next: DiffTarget) => void;
  sources: DataSource[];
  workspaceTables: WorkspaceTableInfo[];
  ucConnections: UCConnection[];
  ucTables: Record<number, UCTableInfo[]>;
}) {
  const [selectedUCId, setSelectedUCId] = useState<number>(() => ucConnections[0]?.id ?? 0);

  const handleKindChange = (kind: DiffTarget['kind']) => {
    switch (kind) {
      case 'source':
        onChange({ kind: 'source', name: sources[0]?.name ?? '' });
        break;
      case 'workspace_table': {
        const first = workspaceTables[0];
        onChange({
          kind: 'workspace_table',
          schema: first?.schema ?? 'main',
          table: first?.name ?? '',
        });
        break;
      }
      case 'uc': {
        const conn = ucConnections.find((c) => c.id === selectedUCId) ?? ucConnections[0];
        onChange({
          kind: 'uc',
          catalog: conn?.catalog_name ?? '',
          schema: '',
          table: '',
        });
        break;
      }
      case 'sql':
        onChange({ kind: 'sql', sql: '' });
        break;
    }
  };

  const ucList = selectedUCId ? ucTables[selectedUCId] ?? [] : [];

  return (
    <div className="rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/70 dark:bg-slate-900/50 p-3 space-y-2">
      <div className="flex items-center justify-between gap-2">
        <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
          {label}
        </span>
        <select
          aria-label={`${label} target kind`}
          value={target.kind}
          onChange={(e) => handleKindChange(e.target.value as DiffTarget['kind'])}
          className="rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2 py-1 text-xs text-slate-900 dark:text-white"
        >
          <option value="source">Registered Source</option>
          <option value="workspace_table">Workspace Table</option>
          <option value="uc" disabled={ucConnections.length === 0}>
            Unity Catalog
          </option>
          <option value="sql">SQL Query</option>
        </select>
      </div>

      {target.kind === 'source' && (
        <select
          aria-label={`${label} source`}
          value={target.name ?? ''}
          onChange={(e) => onChange({ kind: 'source', name: e.target.value })}
          className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-white"
        >
          <option value="">Select a source…</option>
          {sources.map((s) => (
            <option key={s.id} value={s.name}>
              {s.name} ({s.format})
            </option>
          ))}
        </select>
      )}

      {target.kind === 'workspace_table' && (
        <div className="grid grid-cols-3 gap-2">
          <input
            type="text"
            aria-label={`${label} schema`}
            placeholder="schema (main)"
            value={target.schema ?? 'main'}
            onChange={(e) => onChange({ ...target, schema: e.target.value })}
            className="rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2 py-1.5 font-mono text-xs text-slate-900 dark:text-white"
          />
          {workspaceTables.length > 0 ? (
            <select
              aria-label={`${label} workspace table`}
              value={target.table ?? ''}
              onChange={(e) => {
                const match = workspaceTables.find((t) => t.name === e.target.value);
                onChange({
                  kind: 'workspace_table',
                  schema: match?.schema ?? target.schema ?? 'main',
                  table: e.target.value,
                });
              }}
              className="col-span-2 rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-xs text-slate-900 dark:text-white"
            >
              <option value="">Select table…</option>
              {workspaceTables.map((t) => (
                <option key={`${t.schema}.${t.name}`} value={t.name}>
                  {t.schema}.{t.name}
                </option>
              ))}
            </select>
          ) : (
            <input
              type="text"
              aria-label={`${label} table`}
              placeholder="table name"
              value={target.table ?? ''}
              onChange={(e) => onChange({ ...target, table: e.target.value })}
              className="col-span-2 rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-xs text-slate-900 dark:text-white"
            />
          )}
        </div>
      )}

      {target.kind === 'uc' && (
        <div className="space-y-1.5">
          {ucConnections.length > 0 && (
            <select
              aria-label={`${label} UC connection`}
              value={selectedUCId}
              onChange={(e) => {
                const id = Number(e.target.value);
                setSelectedUCId(id);
                const conn = ucConnections.find((c) => c.id === id);
                if (conn) {
                  onChange({ ...target, catalog: conn.catalog_name });
                }
              }}
              className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-white"
            >
              {ucConnections.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} ({c.catalog_name})
                </option>
              ))}
            </select>
          )}
          {ucList.length > 0 ? (
            <select
              aria-label={`${label} UC table`}
              value={target.schema && target.table ? `${target.schema}.${target.table}` : ''}
              onChange={(e) => {
                const [schema, ...rest] = e.target.value.split('.');
                onChange({ ...target, schema: schema ?? '', table: rest.join('.') });
              }}
              className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-xs text-slate-900 dark:text-white"
            >
              <option value="">Select UC table…</option>
              {ucList.map((t) => (
                <option key={`${t.schema}.${t.name}`} value={`${t.schema}.${t.name}`}>
                  {t.schema}.{t.name}
                </option>
              ))}
            </select>
          ) : (
            <div className="grid grid-cols-3 gap-1.5">
              <input
                type="text"
                placeholder="catalog"
                value={target.catalog ?? ''}
                onChange={(e) => onChange({ ...target, catalog: e.target.value })}
                className="rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2 py-1 font-mono text-xs"
              />
              <input
                type="text"
                placeholder="schema"
                value={target.schema ?? ''}
                onChange={(e) => onChange({ ...target, schema: e.target.value })}
                className="rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2 py-1 font-mono text-xs"
              />
              <input
                type="text"
                placeholder="table"
                value={target.table ?? ''}
                onChange={(e) => onChange({ ...target, table: e.target.value })}
                className="rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2 py-1 font-mono text-xs"
              />
            </div>
          )}
        </div>
      )}

      {target.kind === 'sql' && (
        <textarea
          aria-label={`${label} SQL`}
          rows={3}
          placeholder="SELECT id, name, amount FROM my_source"
          value={target.sql ?? ''}
          onChange={(e) => onChange({ kind: 'sql', sql: e.target.value })}
          className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-xs text-slate-900 dark:text-white"
        />
      )}
    </div>
  );
}

function DataDiffView({
  diff,
  sources,
  workspaceTables,
  ucConnections,
  ucTables,
}: DataDiffViewProps) {
  const [saveName, setSaveName] = useState('');
  const { result } = diff;

  const handleSave = async () => {
    const ok = await diff.saveDiff(saveName);
    if (ok) setSaveName('');
  };

  return (
    <div className="flex h-full flex-col overflow-y-auto p-4 space-y-4">
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <TargetPicker
          label="Left Target (Baseline)"
          target={diff.leftTarget}
          onChange={diff.setLeftTarget}
          sources={sources}
          workspaceTables={workspaceTables}
          ucConnections={ucConnections}
          ucTables={ucTables}
        />
        <TargetPicker
          label="Right Target (Comparison)"
          target={diff.rightTarget}
          onChange={diff.setRightTarget}
          sources={sources}
          workspaceTables={workspaceTables}
          ucConnections={ucConnections}
          ucTables={ucTables}
        />
      </div>

      <div className="flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50/60 dark:bg-slate-900/40 p-2.5">
        <div className="flex-1 min-w-[200px]">
          <input
            type="text"
            aria-label="Key columns"
            placeholder="Key column(s), e.g. id or region, id"
            value={diff.keyColumnsInput}
            onChange={(e) => diff.setKeyColumnsInput(e.target.value)}
            className="w-full rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-xs text-slate-900 dark:text-white"
          />
        </div>
        <select
          aria-label="Sample percentage"
          value={diff.samplePct}
          onChange={(e) => diff.setSamplePct(Number(e.target.value))}
          className="rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-white"
        >
          {SAMPLE_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              Sample: {opt.label}
            </option>
          ))}
        </select>
        <button
          type="button"
          onClick={() => void diff.runDiff()}
          disabled={diff.running}
          className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 px-3 py-1.5 text-xs font-semibold text-white cursor-pointer"
        >
          {diff.running ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          ) : (
            <Play className="h-3.5 w-3.5" />
          )}
          Run Diff
        </button>

        <div className="flex items-center gap-1.5 border-l border-slate-200 dark:border-white/10 pl-2">
          <input
            type="text"
            aria-label="Save diff name"
            placeholder="Save diff as…"
            value={saveName}
            onChange={(e) => setSaveName(e.target.value)}
            className="w-36 rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-slate-950 px-2 py-1.5 text-xs text-slate-900 dark:text-white"
          />
          <button
            type="button"
            onClick={() => void handleSave()}
            disabled={diff.saving || !saveName.trim()}
            className="inline-flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-500/10 hover:bg-indigo-500/20 disabled:opacity-40 px-2.5 py-1.5 text-xs font-semibold text-indigo-700 dark:text-indigo-300 cursor-pointer"
          >
            <BookmarkPlus className="h-3.5 w-3.5" />
            Save
          </button>
        </div>
      </div>

      {diff.error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 font-mono text-xs text-rose-700 dark:text-rose-200">
          {diff.error}
        </div>
      )}

      {!result && !diff.running && (
        <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-slate-200 dark:border-white/10 py-12 text-center text-xs text-slate-500 dark:text-slate-400">
          <GitCompareArrows className="mb-2 h-6 w-6 text-emerald-500/70" />
          <p>Select a Left and Right target, specify key column(s), and click Run Diff.</p>
        </div>
      )}

      {result && (
        <div className="space-y-4">
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
            <div className="rounded-xl border border-rose-500/25 bg-rose-500/10 p-3">
              <p className="font-mono text-[10px] uppercase text-rose-600 dark:text-rose-300">
                Left-Only
              </p>
              <p className="mt-1 font-mono text-lg font-bold text-slate-900 dark:text-white">
                {result.left_only_count.toLocaleString()}
              </p>
            </div>
            <div className="rounded-xl border border-emerald-500/25 bg-emerald-500/10 p-3">
              <p className="font-mono text-[10px] uppercase text-emerald-600 dark:text-emerald-300">
                Right-Only
              </p>
              <p className="mt-1 font-mono text-lg font-bold text-slate-900 dark:text-white">
                {result.right_only_count.toLocaleString()}
              </p>
            </div>
            <div className="rounded-xl border border-amber-500/25 bg-amber-500/10 p-3">
              <p className="font-mono text-[10px] uppercase text-amber-600 dark:text-amber-300">
                Changed
              </p>
              <p className="mt-1 font-mono text-lg font-bold text-slate-900 dark:text-white">
                {result.changed_row_count.toLocaleString()}
              </p>
            </div>
            <div className="rounded-xl border border-slate-200 dark:border-white/10 bg-slate-50 dark:bg-slate-900/50 p-3">
              <p className="font-mono text-[10px] uppercase text-slate-500 dark:text-slate-400">
                Unchanged
              </p>
              <p className="mt-1 font-mono text-lg font-bold text-slate-900 dark:text-white">
                {result.unchanged_row_count.toLocaleString()}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-slate-500 dark:text-slate-400">
            <span>Left rows: {result.total_left_rows.toLocaleString()}</span>
            <span>·</span>
            <span>Right rows: {result.total_right_rows.toLocaleString()}</span>
            <span>·</span>
            <span>Sample: {result.sample_pct}%</span>
            <span>·</span>
            <span>{result.duration_ms}ms</span>
          </div>

          {result.schema_changes.length > 0 && (
            <div className="rounded-xl border border-slate-200 dark:border-white/10 p-3 space-y-2">
              <h4 className="font-mono text-[11px] font-semibold uppercase tracking-wider text-slate-600 dark:text-slate-300">
                Schema Changes ({result.schema_changes.length})
              </h4>
              <div className="flex flex-wrap gap-1.5">
                {result.schema_changes.map((sc) => {
                  const badgeCls =
                    sc.change_type === 'added'
                      ? 'border-emerald-500/30 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                      : sc.change_type === 'removed'
                        ? 'border-rose-500/30 bg-rose-500/15 text-rose-700 dark:text-rose-300'
                        : 'border-amber-500/30 bg-amber-500/15 text-amber-700 dark:text-amber-300';
                  return (
                    <span
                      key={`${sc.column}-${sc.change_type}`}
                      className={`inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 font-mono text-[11px] ${badgeCls}`}
                    >
                      <span className="font-semibold">{sc.column}</span>
                      <span>
                        {sc.change_type === 'added' && `+ ${sc.right_type ?? ''}`}
                        {sc.change_type === 'removed' && `- ${sc.left_type ?? ''}`}
                        {sc.change_type === 'type_changed' &&
                          `${sc.left_type ?? ''} → ${sc.right_type ?? ''}`}
                      </span>
                    </span>
                  );
                })}
              </div>
            </div>
          )}

          {result.column_stats.length > 0 && (
            <div className="rounded-xl border border-slate-200 dark:border-white/10 overflow-hidden">
              <div className="border-b border-slate-200 dark:border-white/10 bg-slate-50 dark:bg-slate-900/60 px-3 py-2 font-mono text-[11px] font-semibold uppercase tracking-wider text-slate-600 dark:text-slate-300">
                Column Diff ({result.column_stats.length})
              </div>
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-200 dark:border-white/10 font-mono text-[10px] uppercase text-slate-500 dark:text-slate-400">
                  <tr>
                    <th className="px-3 py-1.5">Column</th>
                    <th className="px-3 py-1.5">Changed</th>
                    <th className="px-3 py-1.5">% Changed</th>
                    <th className="px-3 py-1.5">Sample Diffs</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200/70 dark:divide-white/5">
                  {result.column_stats.map((st) => (
                    <tr key={st.column}>
                      <td className="px-3 py-1.5 font-mono font-medium text-slate-900 dark:text-white">
                        {st.column}
                      </td>
                      <td className="px-3 py-1.5 font-mono text-slate-700 dark:text-slate-300">
                        {st.changed_rows.toLocaleString()}
                      </td>
                      <td className="px-3 py-1.5 font-mono text-slate-700 dark:text-slate-300">
                        {st.changed_pct.toFixed(1)}%
                      </td>
                      <td className="px-3 py-1.5">
                        <div className="flex flex-wrap gap-1">
                          {st.samples.map((s, idx) => (
                            <span
                              key={`${st.column}-s-${idx}`}
                              className="inline-flex items-center gap-1 rounded-md border border-slate-200 dark:border-white/10 bg-slate-100/80 dark:bg-slate-900 px-1.5 py-0.5 font-mono text-[10px]"
                            >
                              <span className="text-slate-500">{s.key}:</span>
                              <span className="text-rose-600 dark:text-rose-300">
                                {String(s.before ?? 'NULL')}
                              </span>
                              <span className="text-slate-400">→</span>
                              <span className="text-emerald-600 dark:text-emerald-300">
                                {String(s.after ?? 'NULL')}
                              </span>
                            </span>
                          ))}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          <div className="rounded-xl border border-slate-200 dark:border-white/10 overflow-hidden">
            <div className="border-b border-slate-200 dark:border-white/10 bg-slate-50 dark:bg-slate-900/60 px-3 py-2 font-mono text-[11px] font-semibold uppercase tracking-wider text-slate-600 dark:text-slate-300">
              Changed & Unmatched Rows ({result.changed_rows.length})
            </div>
            <div className="h-[340px]">
              <DataGrid
                columns={result.changed_rows_columns}
                rows={result.changed_rows}
                emptyMessage="No changed or unmatched rows."
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default memo(DataDiffView);
