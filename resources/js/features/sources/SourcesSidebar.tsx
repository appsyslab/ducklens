import {
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  Cloud,
  Database,
  FolderOpen,
  Layers,
  Loader2,
  Lock,
  Plus,
  RefreshCw,
  Sparkles,
  Table2,
  Trash2,
  Unlock,
} from 'lucide-react';
import { memo } from 'react';
import WorkspaceTableCatalog from '../../components/WorkspaceTableCatalog';
import type {
  AttachedDBTableInfo,
  DataSource,
  UCConnection,
  UCTableInfo,
  WorkspaceTableInfo,
} from '../../types';
import type { ActiveTarget } from '../workbench/types';
import {
  buildAttachedDBTableSelectSQL,
  buildWorkspaceTableSelectSQL,
  isAttachedDBSource,
  isSourceReadOnly,
} from './helpers';

export interface SourcesSidebarProps {
  sources: DataSource[];
  workspaceTables: WorkspaceTableInfo[];
  loadingWorkspaceTables: boolean;
  storageMode: string;
  ucConnections: UCConnection[];
  expandedDBSources: Record<number, boolean>;
  dbTablesBySource: Record<number, AttachedDBTableInfo[]>;
  loadingDBTables: Record<number, boolean>;
  dbTablesError: Record<number, string>;
  sourceWarningsByName: Record<string, string>;
  expandedUC: Record<number, boolean>;
  ucTables: Record<number, UCTableInfo[]>;
  loadingUC: Record<number, boolean>;
  sampleTarget: ActiveTarget | null;
  onOpenAddSource: () => void;
  onOpenUCModal: () => void;
  onLoadDemoSource: () => void;
  onSampleSource: (src: DataSource) => void;
  onSummarizeSource: (src: DataSource) => void;
  onDeleteSource: (src: DataSource) => void;
  onToggleAttachedDB: (src: DataSource) => void;
  onToggleAttachedDBReadOnly: (src: DataSource) => void;
  onRefreshAttachedDBTables: (src: DataSource) => void;
  onSampleAttachedDBTable: (src: DataSource, tbl: AttachedDBTableInfo) => void;
  onSummarizeAttachedDBTable: (src: DataSource, tbl: AttachedDBTableInfo) => void;
  onRefreshWorkspaceTables: () => void;
  onSampleWorkspaceTable: (tbl: WorkspaceTableInfo) => void;
  onSummarizeWorkspaceTable: (tbl: WorkspaceTableInfo) => void;
  onDropWorkspaceTable: (tbl: WorkspaceTableInfo) => void;
  onToggleUCConnection: (conn: UCConnection) => void;
  onRefreshUCTables: (conn: UCConnection) => void;
  onSampleUCTable: (conn: UCConnection, schema: string, table: string) => void;
  onSummarizeUCTable: (conn: UCConnection, schema: string, table: string) => void;
  onInsertSql: (sql: string) => void;
  assetsSection?: React.ReactNode;
}

function SourcesSidebar({
  sources,
  workspaceTables,
  loadingWorkspaceTables,
  storageMode,
  ucConnections,
  expandedDBSources,
  dbTablesBySource,
  loadingDBTables,
  dbTablesError,
  sourceWarningsByName,
  expandedUC,
  ucTables,
  loadingUC,
  sampleTarget,
  onOpenAddSource,
  onOpenUCModal,
  onLoadDemoSource,
  onSampleSource,
  onSummarizeSource,
  onDeleteSource,
  onToggleAttachedDB,
  onToggleAttachedDBReadOnly,
  onRefreshAttachedDBTables,
  onSampleAttachedDBTable,
  onSummarizeAttachedDBTable,
  onRefreshWorkspaceTables,
  onSampleWorkspaceTable,
  onSummarizeWorkspaceTable,
  onDropWorkspaceTable,
  onToggleUCConnection,
  onRefreshUCTables,
  onSampleUCTable,
  onSummarizeUCTable,
  onInsertSql,
  assetsSection,
}: SourcesSidebarProps) {
  return (
    <div className="flex-1 overflow-auto divide-y divide-slate-200/70 dark:divide-white/[0.07]">
      {/* Section 1: Local, ZIP & S3 Sources */}
      <div className="p-3">
        <div className="flex items-center justify-between mb-2.5">
          <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-cyan-400/80">
            Datasets ({sources.length})
          </span>
          <button
            type="button"
            onClick={onOpenAddSource}
            className="inline-flex items-center gap-1 rounded-lg neon-cyan-btn px-2 py-1 text-[11px] font-semibold text-slate-950 transition cursor-pointer"
          >
            <Plus className="h-3 w-3" />
            Add / ZIP
          </button>
        </div>

        <div className="space-y-1.5">
          {sources.length === 0 ? (
            <div className="rounded-xl border border-dashed border-slate-300 dark:border-white/15 bg-slate-50/50 dark:bg-white/[0.02] p-3.5 text-center space-y-2.5">
              <p className="text-[11px] text-slate-500 dark:text-slate-400">
                Load local files or folders, upload a <code className="text-cyan-400">.zip</code>, or mount S3.
              </p>
              <button
                type="button"
                onClick={onLoadDemoSource}
                className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-500/30 bg-cyan-500/10 hover:bg-cyan-500/20 px-3 py-1.5 text-xs font-medium text-cyan-700 dark:text-cyan-300 cursor-pointer"
              >
                <Sparkles className="h-3.5 w-3.5" />
                Load Demo Sales CSV
              </button>
            </div>
          ) : (
            sources.map((src) => {
              const isDB = isAttachedDBSource(src);
              const isRO = isSourceReadOnly(src);
              const isExpanded = !!expandedDBSources[src.id];
              const dbTables = dbTablesBySource[src.id] ?? [];
              const sourceWarning = sourceWarningsByName[src.name];
              const isSelected =
                (sampleTarget?.kind === 'source' && sampleTarget.source.id === src.id) ||
                (sampleTarget?.kind === 'db_table' && sampleTarget.source.id === src.id);
              return (
                <div
                  key={src.id}
                  className={`group rounded-xl border px-2.5 py-2 transition ${
                    isSelected
                      ? 'border-cyan-500/50 bg-cyan-500/10 shadow-[0_0_16px_rgba(34,211,238,0.12)]'
                      : 'border-transparent hover:border-slate-200 dark:hover:border-white/10 hover:bg-slate-100/70 dark:hover:bg-white/[0.04]'
                  }`}
                >
                  <div className="flex items-center justify-between gap-1">
                    <button
                      type="button"
                      onClick={() => (isDB ? onToggleAttachedDB(src) : onSampleSource(src))}
                      className="flex min-w-0 flex-1 items-center gap-1.5 text-left cursor-pointer"
                    >
                      {isDB &&
                        (isExpanded ? (
                          <ChevronDown className="h-3 w-3 shrink-0 text-slate-400" />
                        ) : (
                          <ChevronRight className="h-3 w-3 shrink-0 text-slate-400" />
                        ))}
                      {isDB ? (
                        <Database className="h-3.5 w-3.5 shrink-0 text-emerald-400" />
                      ) : src.source_type === 's3' ? (
                        <Cloud className="h-3.5 w-3.5 shrink-0 text-cyan-400" />
                      ) : (
                        <FolderOpen className="h-3.5 w-3.5 shrink-0 text-amber-400" />
                      )}
                      <span className="truncate font-mono text-xs font-semibold text-slate-900 dark:text-white">
                        {src.name}
                      </span>
                    </button>
                    {sourceWarning && (
                      <span
                        title={`Source warning: ${sourceWarning}`}
                        className="inline-flex shrink-0 items-center gap-0.5 rounded border border-amber-500/40 bg-amber-500/15 px-1 py-0.5 font-mono text-[9px] font-semibold text-amber-700 dark:text-amber-300"
                      >
                        <AlertTriangle className="h-2.5 w-2.5 text-amber-500" />
                      </span>
                    )}
                    <span
                      className={`rounded px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase ${
                        src.format === 'delta'
                          ? 'border border-amber-500/35 bg-amber-500/15 text-amber-700 dark:text-amber-300'
                          : src.format === 'iceberg'
                            ? 'border border-sky-500/35 bg-sky-500/15 text-sky-700 dark:text-sky-300'
                            : isDB
                              ? 'border border-emerald-500/35 bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                              : src.format === 'xlsx'
                                ? 'border border-teal-500/35 bg-teal-500/15 text-teal-700 dark:text-teal-300'
                                : src.format === 'json'
                                  ? 'border border-violet-500/35 bg-violet-500/15 text-violet-700 dark:text-violet-300'
                                  : 'bg-slate-200/80 dark:bg-white/10 text-slate-600 dark:text-slate-300'
                      }`}
                    >
                      {src.format}
                    </span>
                  </div>

                  <p
                    className="mt-1 truncate font-mono text-[10px] text-slate-400 dark:text-slate-500"
                    title={src.path}
                  >
                    {src.path}
                  </p>

                  {isDB ? (
                    <>
                      <div className="mt-2 flex items-center gap-1">
                        <button
                          type="button"
                          onClick={() => onToggleAttachedDB(src)}
                          className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-emerald-400 hover:text-emerald-600 dark:hover:text-emerald-300 cursor-pointer"
                        >
                          {isExpanded ? 'Hide Tables' : 'Tables'}
                        </button>
                        <button
                          type="button"
                          onClick={() => onToggleAttachedDBReadOnly(src)}
                          title={
                            isRO
                              ? 'Read-only mode (click to switch to read-write)'
                              : 'Read-write mode (click to switch to read-only)'
                          }
                          className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[10px] font-medium cursor-pointer ${
                            isRO
                              ? 'border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 text-slate-600 dark:text-slate-300 hover:border-amber-400'
                              : 'border-amber-500/40 bg-amber-500/15 text-amber-700 dark:text-amber-300'
                          }`}
                        >
                          {isRO ? <Lock className="h-2.5 w-2.5" /> : <Unlock className="h-2.5 w-2.5" />}
                          {isRO ? 'RO' : 'RW'}
                        </button>
                        {isExpanded && (
                          <button
                            type="button"
                            onClick={() => onRefreshAttachedDBTables(src)}
                            title="Refresh tables"
                            className="rounded p-0.5 text-slate-400 hover:text-cyan-400 cursor-pointer"
                          >
                            <RefreshCw
                              className={`h-3 w-3 ${loadingDBTables[src.id] ? 'animate-spin' : ''}`}
                            />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => onDeleteSource(src)}
                          title="Detach database"
                          className="ml-auto rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 transition cursor-pointer"
                        >
                          <Trash2 className="h-3 w-3" />
                        </button>
                      </div>

                      {isExpanded && (
                        <div className="mt-2 space-y-1 border-l border-emerald-500/25 pl-2">
                          {loadingDBTables[src.id] ? (
                            <p className="flex items-center gap-1.5 py-1 text-[10px] text-slate-400">
                              <Loader2 className="h-3 w-3 animate-spin" />
                              Loading schema...
                            </p>
                          ) : dbTablesError[src.id] ? (
                            <p className="py-1 text-[10px] text-rose-400">{dbTablesError[src.id]}</p>
                          ) : dbTables.length === 0 ? (
                            <p className="py-1 text-[10px] text-slate-400">
                              No tables found in this database.
                            </p>
                          ) : (
                            dbTables.map((tbl) => {
                              const tblLabel =
                                tbl.schema && tbl.schema !== 'main'
                                  ? `${tbl.schema}.${tbl.name}`
                                  : tbl.name;
                              return (
                                <div
                                  key={`${tbl.schema}.${tbl.name}`}
                                  className="rounded-lg border border-slate-200/70 dark:border-white/[0.06] bg-white/60 dark:bg-black/25 px-2 py-1.5"
                                >
                                  <div className="flex items-center justify-between gap-1">
                                    <span
                                      className="flex min-w-0 items-center gap-1 font-mono text-[11px] font-medium text-slate-800 dark:text-slate-200 truncate"
                                      title={`${tblLabel} (${tbl.columns.length} columns)`}
                                    >
                                      <Table2 className="h-3 w-3 shrink-0 text-emerald-400" />
                                      <span className="truncate">{tblLabel}</span>
                                    </span>
                                    <span className="shrink-0 font-mono text-[9px] uppercase text-slate-400">
                                      {tbl.type}
                                    </span>
                                  </div>
                                  <div className="mt-1 flex items-center gap-1">
                                    <button
                                      type="button"
                                      onClick={() => onSampleAttachedDBTable(src, tbl)}
                                      className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] font-medium text-slate-600 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-400 cursor-pointer"
                                    >
                                      Sample
                                    </button>
                                    <button
                                      type="button"
                                      onClick={() => onSummarizeAttachedDBTable(src, tbl)}
                                      className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] font-medium text-slate-600 dark:text-slate-300 hover:border-amber-400 hover:text-amber-400 cursor-pointer"
                                    >
                                      Summarize
                                    </button>
                                    <button
                                      type="button"
                                      onClick={() =>
                                        onInsertSql(buildAttachedDBTableSelectSQL(src, tbl))
                                      }
                                      className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] font-medium text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                                    >
                                      SQL
                                    </button>
                                  </div>
                                </div>
                              );
                            })
                          )}
                        </div>
                      )}
                    </>
                  ) : (
                    <div className="mt-2 flex items-center gap-1">
                      <button
                        type="button"
                        onClick={() => onSampleSource(src)}
                        className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-600 dark:hover:text-cyan-300 cursor-pointer"
                      >
                        Sample
                      </button>
                      <button
                        type="button"
                        onClick={() => onSummarizeSource(src)}
                        className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-amber-400 hover:text-amber-600 dark:hover:text-amber-300 cursor-pointer"
                      >
                        Summarize
                      </button>
                      <button
                        type="button"
                        onClick={() => onInsertSql(`SELECT *\nFROM "${src.name}"\nLIMIT 100;`)}
                        className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                      >
                        SQL
                      </button>
                      <button
                        type="button"
                        onClick={() => onDeleteSource(src)}
                        title="Remove source"
                        className="ml-auto rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 transition cursor-pointer"
                      >
                        <Trash2 className="h-3 w-3" />
                      </button>
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
      </div>

      {/* Section 1b: Persistent Workspace Table Catalog */}
      <WorkspaceTableCatalog
        tables={workspaceTables}
        loading={loadingWorkspaceTables}
        storageMode={storageMode}
        selectedKey={
          sampleTarget?.kind === 'workspace_table'
            ? `${sampleTarget.schema}.${sampleTarget.table}`
            : null
        }
        onRefresh={onRefreshWorkspaceTables}
        onSample={onSampleWorkspaceTable}
        onSummarize={onSummarizeWorkspaceTable}
        onInsertSelect={(tbl) => onInsertSql(buildWorkspaceTableSelectSQL(tbl))}
        onDrop={onDropWorkspaceTable}
      />

      {/* Section 2: Workspace Saved Assets */}
      {assetsSection}

      {/* Section 3: Databricks Unity Catalog Explorer */}
      <div className="p-3">
        <div className="flex items-center justify-between mb-2.5">
          <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-orange-600 dark:text-orange-400/90">
            Unity Catalog ({ucConnections.length})
          </span>
          <button
            type="button"
            onClick={onOpenUCModal}
            className="inline-flex items-center gap-1 rounded-lg border border-orange-500/30 bg-orange-500/10 hover:bg-orange-500/20 px-2 py-1 text-[11px] font-semibold text-orange-700 dark:text-orange-300 transition cursor-pointer"
          >
            <Plus className="h-3 w-3" />
            Attach
          </button>
        </div>

        {ucConnections.length === 0 ? (
          <div className="rounded-xl border border-dashed border-orange-500/25 bg-orange-500/[0.04] p-3 text-center">
            <p className="text-[11px] text-slate-500 dark:text-slate-400">
              Attach Databricks UC to browse Delta tables and run{' '}
              <code className="text-orange-400">SUMMARIZE</code>.
            </p>
          </div>
        ) : (
          <div className="space-y-1.5">
            {ucConnections.map((conn) => {
              const isOpen = !!expandedUC[conn.id];
              const tables = ucTables[conn.id] ?? [];
              const isLoading = !!loadingUC[conn.id];

              const grouped = tables.reduce<Record<string, UCTableInfo[]>>((acc, t) => {
                (acc[t.schema] ??= []).push(t);
                return acc;
              }, {});

              return (
                <div
                  key={conn.id}
                  className="rounded-xl border border-slate-200/80 dark:border-white/[0.08] bg-white/50 dark:bg-black/25 overflow-hidden"
                >
                  <div className="flex items-center justify-between px-2.5 py-2">
                    <button
                      type="button"
                      onClick={() => onToggleUCConnection(conn)}
                      className="flex min-w-0 flex-1 items-center gap-1.5 text-left cursor-pointer"
                    >
                      {isOpen ? (
                        <ChevronDown className="h-3.5 w-3.5 text-orange-400 shrink-0" />
                      ) : (
                        <ChevronRight className="h-3.5 w-3.5 text-slate-400 shrink-0" />
                      )}
                      <Layers className="h-3.5 w-3.5 text-orange-500 shrink-0" />
                      <span className="truncate font-mono text-xs font-semibold text-slate-900 dark:text-white">
                        {conn.name}
                      </span>
                      <span className="rounded bg-orange-500/15 px-1.5 py-0.5 font-mono text-[9px] text-orange-600 dark:text-orange-300">
                        {conn.catalog_name}
                      </span>
                    </button>
                    <button
                      type="button"
                      onClick={() => onRefreshUCTables(conn)}
                      title="Refresh catalog tables"
                      className="rounded p-1 text-slate-400 hover:text-cyan-400 cursor-pointer"
                    >
                      <RefreshCw className={`h-3 w-3 ${isLoading ? 'animate-spin text-cyan-400' : ''}`} />
                    </button>
                  </div>

                  {isOpen && (
                    <div className="border-t border-slate-200/70 dark:border-white/[0.06] px-2.5 py-2 space-y-2 max-h-60 overflow-auto">
                      {isLoading ? (
                        <p className="font-mono text-[11px] text-cyan-500 animate-pulse py-1">
                          Loading UC metadata...
                        </p>
                      ) : tables.length === 0 ? (
                        <p className="text-[11px] text-slate-400 py-1">
                          No tables found in catalog.
                        </p>
                      ) : (
                        Object.entries(grouped).map(([schemaName, schemaTables]) => (
                          <div key={schemaName} className="space-y-1">
                            <p className="font-mono text-[10px] font-semibold text-slate-400 uppercase tracking-wider">
                              {schemaName}
                            </p>
                            {schemaTables.map((tbl) => (
                              <div
                                key={`${schemaName}.${tbl.name}`}
                                className="rounded-lg border border-transparent hover:border-white/10 hover:bg-white/[0.04] px-2 py-1.5"
                              >
                                <div className="flex items-center gap-1.5">
                                  <Table2 className="h-3 w-3 text-cyan-400 shrink-0" />
                                  <span className="truncate font-mono text-[11px] text-slate-800 dark:text-slate-200">
                                    {tbl.name}
                                  </span>
                                </div>
                                <div className="mt-1 flex items-center gap-1 pl-4">
                                  <button
                                    type="button"
                                    onClick={() => onSampleUCTable(conn, schemaName, tbl.name)}
                                    className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                                  >
                                    Sample
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() => onSummarizeUCTable(conn, schemaName, tbl.name)}
                                    className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] text-slate-600 dark:text-slate-300 hover:border-amber-400 cursor-pointer"
                                  >
                                    Summarize
                                  </button>
                                  <button
                                    type="button"
                                    onClick={() =>
                                      onInsertSql(
                                        `SELECT *\nFROM "${conn.name}"."${schemaName}"."${tbl.name}"\nLIMIT 100;`,
                                      )
                                    }
                                    className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                                  >
                                    SQL
                                  </button>
                                </div>
                              </div>
                            ))}
                          </div>
                        ))
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}

export default memo(SourcesSidebar);
