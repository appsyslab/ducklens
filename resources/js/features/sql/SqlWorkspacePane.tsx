import {
  Activity,
  BookmarkPlus,
  Code2,
  Download,
  Gauge,
  Loader2,
  Play,
  Square,
  Terminal,
  Wand2,
  Zap,
} from 'lucide-react';
import { Suspense, lazy, memo, useCallback, useEffect, useRef, useState } from 'react';
import SqlParamsBar from '../../components/SqlParamsBar';
import SqlTabBar from '../../components/SqlTabBar';
import { BUILTIN_SQL_SNIPPETS } from '../../lib/sqlParams';
import { ROW_LIMIT_PRESETS } from '../workbench/types';
import { useSqlContext } from './SqlContext';

const SqlEditor = lazy(() => import('../../components/SqlEditor'));

export interface SqlWorkspacePaneProps {
  workspaceId: number;
  visible: boolean;
  schemaMap: Record<string, string[]>;
  dark: boolean;
  loadingSummary: boolean;
  onSummarizeSql: (sql: string, params: ReturnType<typeof useSqlContext>['activeParams']) => void;
}

function SqlWorkspacePane({
  workspaceId,
  visible,
  schemaMap,
  dark,
  loadingSummary,
  onSummarizeSql,
}: SqlWorkspacePaneProps) {
  const {
    sqlTabs,
    activeSqlTabId,
    sql,
    activeParams,
    selectedSQL,
    setSelectedSQL,
    profileEnabled,
    setProfileEnabled,
    instantRunEnabled,
    setInstantRunEnabled,
    maxRows,
    setMaxRows,
    runningSQL,
    savedQueries,
    showSaveQueryForm,
    setShowSaveQueryForm,
    saveQueryName,
    setSaveQueryName,
    savingQuery,
    setSql,
    setActiveParams,
    createSqlTab,
    selectSqlTab,
    renameSqlTab,
    closeSqlTab,
    formatCurrentSql,
    runSQL,
    cancelActiveQuery,
    exportQuery,
    saveCurrentQuery,
    openSavedQuery,
  } = useSqlContext();

  const [showSnippetsPopover, setShowSnippetsPopover] = useState(false);
  const snippetsMenuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    setShowSnippetsPopover(false);
  }, [workspaceId]);

  useEffect(() => {
    if (!showSnippetsPopover) return;
    function onPointerDown(e: MouseEvent) {
      if (snippetsMenuRef.current && !snippetsMenuRef.current.contains(e.target as Node)) {
        setShowSnippetsPopover(false);
      }
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') setShowSnippetsPopover(false);
    }
    window.addEventListener('mousedown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('mousedown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [showSnippetsPopover]);

  const handleEditorRun = useCallback(
    (q: string) => {
      void runSQL(q);
    },
    [runSQL],
  );

  const handleParamsChange = useCallback(
    (next: typeof activeParams) => {
      setActiveParams(next);
    },
    [setActiveParams],
  );

  if (!visible) return null;

  return (
    <section
      className={`flex flex-col rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel shrink-0 overflow-visible shadow-xl ${
        activeParams.length > 0 ? 'min-h-72 max-h-[26rem]' : 'h-64'
      }`}
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/80 dark:border-white/[0.08] bg-slate-50/70 dark:bg-white/[0.02] px-4 py-2">
        <div className="flex items-center gap-2">
          <Terminal className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400 hidden sm:block" />
          <button
            type="button"
            onClick={() => void runSQL(selectedSQL || sql)}
            disabled={runningSQL || !sql.trim()}
            className="inline-flex items-center gap-1.5 rounded-xl neon-cyan-btn disabled:opacity-50 px-3.5 py-1.5 text-xs font-semibold text-slate-950 transition cursor-pointer"
          >
            <Play className="h-3.5 w-3.5 fill-current" />
            {runningSQL
              ? 'Executing...'
              : selectedSQL
                ? 'Run Selection'
                : profileEnabled
                  ? 'Run & Profile'
                  : 'Run SQL'}
          </button>

          <button
            type="button"
            onClick={() => setProfileEnabled((prev) => !prev)}
            aria-pressed={profileEnabled}
            title="Turn on DuckDB query profiling when you run SQL"
            className={`inline-flex items-center gap-1 rounded-xl border px-2.5 py-1.5 text-xs font-semibold transition cursor-pointer ${
              profileEnabled
                ? 'border-violet-500/50 bg-violet-500/20 text-violet-700 dark:text-violet-200'
                : 'border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] text-slate-600 dark:text-slate-300 hover:border-violet-400'
            }`}
          >
            <Gauge className="h-3.5 w-3.5" />
            Profile
          </button>

          <button
            type="button"
            onClick={() => setInstantRunEnabled((prev) => !prev)}
            aria-pressed={instantRunEnabled}
            title="Auto-run safe single SELECT/WITH queries after 400ms pause (clamped to LIMIT 1000)"
            className={`inline-flex items-center gap-1 rounded-xl border px-2.5 py-1.5 text-xs font-semibold transition cursor-pointer ${
              instantRunEnabled
                ? 'border-emerald-500/50 bg-emerald-500/20 text-emerald-700 dark:text-emerald-200'
                : 'border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] text-slate-600 dark:text-slate-300 hover:border-emerald-400'
            }`}
          >
            <Zap className="h-3.5 w-3.5" />
            Instant Run
          </button>

          {runningSQL && (
            <button
              type="button"
              onClick={() => void cancelActiveQuery()}
              className="inline-flex items-center gap-1 rounded-xl border border-rose-500/40 bg-rose-500/15 hover:bg-rose-500/25 px-2.5 py-1.5 text-xs font-semibold text-rose-600 dark:text-rose-300 cursor-pointer"
            >
              <Square className="h-3 w-3 fill-current" />
              Cancel
            </button>
          )}

          <button
            type="button"
            onClick={() => onSummarizeSql(sql, activeParams)}
            disabled={loadingSummary || !sql.trim()}
            className="inline-flex items-center gap-1.5 rounded-xl border border-amber-500/35 bg-amber-500/10 hover:bg-amber-500/20 disabled:opacity-50 px-3 py-1.5 text-xs font-semibold text-amber-700 dark:text-amber-300 transition cursor-pointer"
          >
            {loadingSummary ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Activity className="h-3.5 w-3.5" />
            )}
            {loadingSummary ? 'Summarizing...' : 'Summarize SQL'}
          </button>

          <button
            type="button"
            onClick={formatCurrentSql}
            disabled={!sql.trim()}
            title="Format SQL (⌘/Ctrl + Shift + F)"
            className="inline-flex items-center gap-1 rounded-xl border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] disabled:opacity-40 px-2.5 py-1.5 text-xs font-medium text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
          >
            <Wand2 className="h-3.5 w-3.5" />
            Format
          </button>

          {/* SQL Snippets & Saved Query Templates Popover */}
          <div className="relative" ref={snippetsMenuRef}>
            <button
              type="button"
              onClick={() => setShowSnippetsPopover((v) => !v)}
              aria-expanded={showSnippetsPopover}
              title="Insert a SQL template or saved query"
              className={`inline-flex items-center gap-1 rounded-xl border px-2.5 py-1.5 text-xs font-medium transition cursor-pointer ${
                showSnippetsPopover
                  ? 'border-cyan-500/50 bg-cyan-500/15 text-cyan-700 dark:text-cyan-200'
                  : 'border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] text-slate-600 dark:text-slate-300 hover:border-cyan-400'
              }`}
            >
              <Code2 className="h-3.5 w-3.5" />
              Snippets
            </button>

            {showSnippetsPopover && (
              <div className="absolute left-0 top-full z-40 mt-1.5 w-80 max-h-96 overflow-auto rounded-2xl border border-slate-200 dark:border-white/15 bg-white dark:bg-slate-950 p-2 shadow-2xl space-y-2">
                <div>
                  <p className="px-2 py-1 font-mono text-[10px] font-semibold uppercase tracking-widest text-cyan-600 dark:text-cyan-400">
                    Built-in Templates
                  </p>
                  <div className="space-y-1">
                    {BUILTIN_SQL_SNIPPETS.map((snippet) => (
                      <button
                        key={snippet.id}
                        type="button"
                        onClick={() => {
                          setSql(snippet.sql);
                          setShowSnippetsPopover(false);
                        }}
                        className="w-full rounded-xl px-2.5 py-1.5 text-left hover:bg-slate-100 dark:hover:bg-white/[0.06] transition cursor-pointer"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-semibold text-slate-900 dark:text-white">
                            {snippet.title}
                          </span>
                          <span className="rounded bg-cyan-500/10 px-1.5 py-0.5 font-mono text-[9px] text-cyan-700 dark:text-cyan-300">
                            {snippet.category}
                          </span>
                        </div>
                        <p className="mt-0.5 text-[11px] text-slate-500 dark:text-slate-400">
                          {snippet.description}
                        </p>
                      </button>
                    ))}
                  </div>
                </div>

                {savedQueries.length > 0 && (
                  <div className="border-t border-slate-200 dark:border-white/10 pt-2">
                    <p className="px-2 py-1 font-mono text-[10px] font-semibold uppercase tracking-widest text-indigo-600 dark:text-indigo-400">
                      Workspace Saved Queries ({savedQueries.length})
                    </p>
                    <div className="space-y-1">
                      {savedQueries.map((sq) => (
                        <button
                          key={`snip-sq-${sq.id}`}
                          type="button"
                          onClick={() => {
                            openSavedQuery(sq);
                            setShowSnippetsPopover(false);
                          }}
                          className="w-full rounded-xl px-2.5 py-1.5 text-left hover:bg-indigo-500/10 transition cursor-pointer"
                        >
                          <p className="truncate text-xs font-semibold text-slate-900 dark:text-white">
                            {sq.name}
                          </p>
                          <p className="mt-0.5 truncate font-mono text-[10px] text-slate-400">
                            {sq.sql.replace(/\s+/g, ' ')}
                          </p>
                        </button>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>

          {showSaveQueryForm ? (
            <div className="inline-flex items-center gap-1.5">
              <input
                type="text"
                value={saveQueryName}
                onChange={(e) => setSaveQueryName(e.target.value)}
                placeholder="Query asset name..."
                autoFocus
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void saveCurrentQuery();
                  if (e.key === 'Escape') setShowSaveQueryForm(false);
                }}
                className="w-40 rounded-lg border border-indigo-400/50 bg-white dark:bg-black/40 px-2.5 py-1 text-xs focus:outline-none"
              />
              <button
                type="button"
                onClick={() => void saveCurrentQuery()}
                disabled={savingQuery || !saveQueryName.trim()}
                className="rounded-lg bg-indigo-500 hover:bg-indigo-400 disabled:opacity-50 px-2.5 py-1 text-xs font-semibold text-white cursor-pointer"
              >
                {savingQuery ? '...' : 'Save'}
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => setShowSaveQueryForm(true)}
              disabled={!sql.trim()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-indigo-500/35 bg-indigo-500/10 hover:bg-indigo-500/20 disabled:opacity-40 px-2.5 py-1.5 text-xs font-medium text-indigo-700 dark:text-indigo-300 transition cursor-pointer"
            >
              <BookmarkPlus className="h-3.5 w-3.5" />
              Save Asset
            </button>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <label className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] px-2 py-1 text-[11px] font-medium text-slate-600 dark:text-slate-300">
            <span className="text-slate-400 dark:text-slate-400">Limit</span>
            <select
              value={maxRows}
              onChange={(e) => setMaxRows(Number(e.target.value))}
              aria-label="Row limit"
              className="bg-transparent font-mono text-[11px] font-semibold text-slate-800 dark:text-cyan-300 focus:outline-none cursor-pointer"
            >
              {ROW_LIMIT_PRESETS.map((preset) => (
                <option
                  key={preset}
                  value={preset}
                  className="bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100"
                >
                  {preset.toLocaleString()}
                </option>
              ))}
            </select>
          </label>
          <button
            type="button"
            onClick={() => void exportQuery('csv')}
            disabled={!sql.trim()}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] disabled:opacity-40 px-2 py-1 text-[11px] font-medium text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
          >
            <Download className="h-3 w-3" />
            CSV
          </button>
          <button
            type="button"
            onClick={() => void exportQuery('json')}
            disabled={!sql.trim()}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] disabled:opacity-40 px-2 py-1 text-[11px] font-medium text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
          >
            <Download className="h-3 w-3" />
            JSON
          </button>
          <button
            type="button"
            onClick={() => void exportQuery('parquet')}
            disabled={!sql.trim()}
            className="inline-flex items-center gap-1 rounded-lg border border-amber-500/30 bg-amber-500/10 disabled:opacity-40 px-2 py-1 text-[11px] font-medium text-amber-700 dark:text-amber-300 hover:bg-amber-500/20 cursor-pointer"
          >
            <Download className="h-3 w-3" />
            Parquet
          </button>
        </div>
      </div>

      <SqlTabBar
        tabs={sqlTabs}
        activeTabId={activeSqlTabId}
        onSelect={selectSqlTab}
        onCreate={createSqlTab}
        onRename={renameSqlTab}
        onClose={closeSqlTab}
      />

      <SqlParamsBar sql={sql} params={activeParams} onChange={handleParamsChange} />

      <div className="flex-1 min-h-[120px] overflow-hidden rounded-b-2xl">
        <Suspense
          fallback={
            <div className="flex h-full items-center justify-center font-mono text-xs text-slate-400">
              Loading SQL editor...
            </div>
          }
        >
          <SqlEditor
            key={`${workspaceId}:${activeSqlTabId}`}
            value={sql}
            onChange={setSql}
            onRun={handleEditorRun}
            onSelectionChange={setSelectedSQL}
            schema={schemaMap}
            dark={dark}
          />
        </Suspense>
      </div>
    </section>
  );
}

export default memo(SqlWorkspacePane);
