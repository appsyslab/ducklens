import {
  AlertTriangle,
  BarChart3,
  BookOpen,
  ChevronLeft,
  ChevronRight,
  FileSpreadsheet,
  Gauge,
  GitCompareArrows,
  LayoutDashboard,
  LineChart,
  Loader2,
  ShieldCheck,
  Table2,
} from 'lucide-react';
import { Suspense, lazy, memo, useCallback } from 'react';
import ChartView from '../../components/ChartView';
import DashboardView from '../../components/DashboardView';
import DataGrid from '../../components/DataGrid';
import QueryProfilerView from '../../components/QueryProfilerView';
import SummarizeView from '../../components/SummarizeView';
import type {
  ColumnInfo,
  DataSource,
  Notebook,
  SourceWarning,
  UCConnection,
  UCTableInfo,
  Visualization,
  Workspace,
  WorkspaceTableInfo,
} from '../../types';
import ContractsView from '../contracts/ContractsView';
import type { ContractsController } from '../contracts/useContracts';
import DataDiffView from '../diff/DataDiffView';
import type { DataDiffController } from '../diff/useDataDiff';
import { useSqlContext } from '../sql/SqlContext';
import { useResultsContext } from './ResultsContext';

const NotebookView = lazy(() => import('../../components/NotebookView'));

const EMPTY_COLUMNS: ColumnInfo[] = [];
const EMPTY_ROWS: unknown[][] = [];

function SourceWarningsBanner({ warnings }: { warnings?: SourceWarning[] }) {
  if (!warnings || warnings.length === 0) return null;
  return (
    <div className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200">
      <div className="flex items-start gap-2">
        <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
        <div className="min-w-0 space-y-0.5">
          <p className="font-semibold">
            {warnings.length === 1
              ? '1 workspace source could not be loaded for this session:'
              : `${warnings.length} workspace sources could not be loaded for this session:`}
          </p>
          <ul className="space-y-0.5 font-mono text-[11px]">
            {warnings.map((w, idx) => (
              <li key={`${w.name}-${idx}`} className="truncate" title={`${w.name}: ${w.error}`}>
                <span className="font-semibold">{w.name}</span>: {w.error}
              </li>
            ))}
          </ul>
        </div>
      </div>
    </div>
  );
}

function ProfileTabContent() {
  const { queryResult } = useResultsContext();
  const { sql, selectedSQL, runningSQL, runSQL } = useSqlContext();

  const handleRunProfile = useCallback(() => {
    void runSQL(selectedSQL || sql, { forceProfile: true, focusProfile: true });
  }, [runSQL, selectedSQL, sql]);

  return (
    <QueryProfilerView
      profile={queryResult?.profile ?? null}
      loading={runningSQL}
      canRunProfile={!!sql.trim()}
      onRunProfile={handleRunProfile}
    />
  );
}

interface VisualizationsTabContentProps {
  workspaceId: number;
  visualizations: Visualization[];
  activeSavedViz: Visualization | null;
  onSaved: (v: Visualization) => void;
  onDeleted: (id: number) => void;
  onSelectSaved: (v: Visualization) => void;
}

function VisualizationsTabContent({
  workspaceId,
  visualizations,
  activeSavedViz,
  onSaved,
  onDeleted,
  onSelectSaved,
}: VisualizationsTabContentProps) {
  const { queryResult } = useResultsContext();
  const { sql, activeParams } = useSqlContext();

  return (
    <ChartView
      workspaceId={workspaceId}
      sql={sql}
      sqlParams={activeParams}
      queryResult={queryResult}
      savedVisualizations={visualizations}
      activeSavedViz={activeSavedViz}
      onSaved={onSaved}
      onDeleted={onDeleted}
      onSelectSaved={onSelectSaved}
    />
  );
}

export interface ResultsPaneProps {
  activeWorkspace: Workspace;
  sourcesCount: number;
  savedQueriesCount: number;
  visualizations: Visualization[];
  activeSavedViz: Visualization | null;
  notebooks: Notebook[];
  activeNotebook: Notebook | null;
  onVisualizationSaved: (v: Visualization) => void;
  onVisualizationDeleted: (id: number) => void;
  onOpenSavedVisualization: (v: Visualization) => void;
  onVisualizationsRefreshed: (updated: Visualization[]) => void;
  onNotebookSaved: (nb: Notebook, isNew: boolean) => void;
  onNewNotebook: () => void;
  onRerunSummary: () => void;
  onGenerateContract?: () => void;
  diff?: DataDiffController;
  contracts?: ContractsController;
  diffTargets?: {
    sources: DataSource[];
    workspaceTables: WorkspaceTableInfo[];
    ucConnections: UCConnection[];
    ucTables: Record<number, UCTableInfo[]>;
  };
}

function ResultsPane({
  activeWorkspace,
  sourcesCount,
  savedQueriesCount,
  visualizations,
  activeSavedViz,
  notebooks,
  activeNotebook,
  onVisualizationSaved,
  onVisualizationDeleted,
  onOpenSavedVisualization,
  onVisualizationsRefreshed,
  onNotebookSaved,
  onNewNotebook,
  onRerunSummary,
  onGenerateContract,
  diff,
  contracts,
  diffTargets,
}: ResultsPaneProps) {
  const {
    activeTab,
    setActiveTab,
    queryResult,
    sampleTarget,
    sampleResult,
    sampleOffset,
    loadingSample,
    sampleLabel,
    summaryResult,
    samplePercent,
    setSamplePercent,
    loadingSummary,
    summaryLabel,
    pageSample,
  } = useResultsContext();

  return (
    <section className="flex flex-1 flex-col min-h-0 rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel overflow-hidden shadow-xl">
      <div className="flex items-center justify-between border-b border-slate-200/80 dark:border-white/[0.08] bg-slate-50/70 dark:bg-white/[0.02] px-4">
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => setActiveTab('results')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'results'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            <Table2 className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
            SQL Results
            {queryResult && (
              <span className="rounded-md bg-cyan-500/15 px-1.5 py-0.5 font-mono text-[10px] text-cyan-700 dark:text-cyan-300">
                {queryResult.row_count.toLocaleString()}
                {queryResult.truncated ? '+' : ''}
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setActiveTab('profile')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'profile'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            <Gauge className="h-3.5 w-3.5 text-violet-500 dark:text-violet-400" />
            Query Profile
            {queryResult?.profile && (
              <span className="rounded-md bg-violet-500/15 px-1.5 py-0.5 font-mono text-[10px] text-violet-700 dark:text-violet-300">
                {queryResult.profile.operator_count} ops
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setActiveTab('sample')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'sample'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            <FileSpreadsheet className="h-3.5 w-3.5 text-amber-500 dark:text-amber-400" />
            Sample Data
            {sampleLabel && (
              <span className="rounded-md bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-700 dark:text-amber-300 max-w-[180px] truncate">
                {sampleLabel}
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setActiveTab('summarize')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'summarize'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            {loadingSummary ? (
              <Loader2 className="h-3.5 w-3.5 text-cyan-400 animate-spin" />
            ) : (
              <BarChart3 className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400" />
            )}
            Summarize Profile
          </button>

          <button
            type="button"
            onClick={() => setActiveTab('visualizations')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'visualizations'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            <LineChart className="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
            Visualizations
            {visualizations.length > 0 && (
              <span className="rounded-md bg-indigo-500/15 px-1.5 py-0.5 font-mono text-[10px] text-indigo-700 dark:text-indigo-300">
                {visualizations.length}
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setActiveTab('notebooks')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'notebooks'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            <BookOpen className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
            Notebooks
            {notebooks.length > 0 && (
              <span className="rounded-md bg-cyan-500/15 px-1.5 py-0.5 font-mono text-[10px] text-cyan-700 dark:text-cyan-300">
                {notebooks.length}
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setActiveTab('dashboard')}
            className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
              activeTab === 'dashboard'
                ? 'border-cyan-400 text-slate-900 dark:text-white'
                : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
            }`}
          >
            <LayoutDashboard className="h-3.5 w-3.5 text-amber-500 dark:text-amber-400" />
            Dashboard
          </button>

          {diff && (
            <button
              type="button"
              onClick={() => setActiveTab('diff')}
              className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
                activeTab === 'diff'
                  ? 'border-emerald-400 text-slate-900 dark:text-white'
                  : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
              }`}
            >
              <GitCompareArrows className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400" />
              Diff
            </button>
          )}
          {contracts && (
            <button
              type="button"
              onClick={() => setActiveTab('contracts')}
              className={`inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-xs font-semibold transition cursor-pointer ${
                activeTab === 'contracts'
                  ? 'border-cyan-400 text-slate-900 dark:text-white'
                  : 'border-transparent text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
              }`}
            >
              <ShieldCheck className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
              Contracts
              {contracts.contracts.length > 0 && (
                <span className="rounded-md bg-cyan-500/15 px-1.5 py-0.5 font-mono text-[10px] text-cyan-700 dark:text-cyan-300">
                  {contracts.contracts.length}
                </span>
              )}
            </button>
          )}
        </div>

        {activeTab === 'results' && queryResult && (
          <span className="font-mono text-[11px] text-cyan-600 dark:text-cyan-300">
            {queryResult.duration_ms}ms
            {queryResult.truncated
              ? ` · Capped at ${queryResult.row_count.toLocaleString()} rows`
              : ''}
          </span>
        )}

        {activeTab === 'sample' && sampleTarget && sampleTarget.kind !== 'sql' && (
          <div className="flex items-center gap-2 text-xs">
            <button
              type="button"
              disabled={sampleOffset === 0 || loadingSample}
              onClick={() => pageSample(Math.max(0, sampleOffset - 100))}
              className="rounded-lg border border-slate-200 dark:border-white/10 p-1 disabled:opacity-40 hover:border-cyan-400 cursor-pointer"
            >
              <ChevronLeft className="h-3.5 w-3.5" />
            </button>
            <span className="font-mono text-[11px] text-slate-500 dark:text-slate-400">
              Rows {sampleOffset + 1}–{sampleOffset + (sampleResult?.row_count ?? 0)}
            </span>
            <button
              type="button"
              disabled={(sampleResult?.row_count ?? 0) < 100 || loadingSample}
              onClick={() => pageSample(sampleOffset + 100)}
              className="rounded-lg border border-slate-200 dark:border-white/10 p-1 disabled:opacity-40 hover:border-cyan-400 cursor-pointer"
            >
              <ChevronRight className="h-3.5 w-3.5" />
            </button>
          </div>
        )}
      </div>

      <div className="flex-1 min-h-0">
        {activeTab === 'results' && (
          <div className="flex h-full flex-col">
            <SourceWarningsBanner warnings={queryResult?.source_warnings} />
            <div className="flex-1 min-h-0">
              <DataGrid
                columns={queryResult?.columns ?? EMPTY_COLUMNS}
                rows={queryResult?.rows ?? EMPTY_ROWS}
                emptyMessage="Run a SQL query (⌘/Ctrl + Enter) to see results here."
              />
            </div>
          </div>
        )}

        {activeTab === 'profile' && <ProfileTabContent />}

        {activeTab === 'sample' && (
          <div className="flex h-full flex-col">
            <SourceWarningsBanner warnings={sampleResult?.source_warnings} />
            <div className="flex-1 min-h-0">
              <DataGrid
                columns={sampleResult?.columns ?? EMPTY_COLUMNS}
                rows={sampleResult?.rows ?? EMPTY_ROWS}
                emptyMessage={
                  loadingSample
                    ? 'Streaming sample rows from DuckDB...'
                    : 'Select any dataset or Unity Catalog table to preview sample rows.'
                }
              />
            </div>
          </div>
        )}

        {activeTab === 'summarize' && (
          <SummarizeView
            summary={summaryResult}
            loading={loadingSummary}
            label={summaryLabel}
            samplePercent={samplePercent}
            onSamplePercentChange={setSamplePercent}
            onRerun={onRerunSummary}
            onGenerateContract={onGenerateContract}
            generatingContract={contracts?.generating}
          />
        )}

        {activeTab === 'visualizations' && (
          <VisualizationsTabContent
            workspaceId={activeWorkspace.id}
            visualizations={visualizations}
            activeSavedViz={activeSavedViz}
            onSaved={onVisualizationSaved}
            onDeleted={onVisualizationDeleted}
            onSelectSaved={onOpenSavedVisualization}
          />
        )}

        {activeTab === 'notebooks' && (
          <Suspense
            fallback={
              <div className="flex h-full items-center justify-center font-mono text-xs text-slate-400">
                Loading Jupyter Notebook...
              </div>
            }
          >
            <NotebookView
              workspaceId={activeWorkspace.id}
              activeNotebook={activeNotebook}
              onSaved={onNotebookSaved}
              onNew={onNewNotebook}
            />
          </Suspense>
        )}

        {activeTab === 'dashboard' && (
          <DashboardView
            workspace={activeWorkspace}
            counts={{
              sources: sourcesCount,
              savedQueries: savedQueriesCount,
              visualizations: visualizations.length,
              notebooks: notebooks.length,
            }}
            visualizations={visualizations}
            onRefreshed={onVisualizationsRefreshed}
            onOpenVisualization={onOpenSavedVisualization}
          />
        )}

        {activeTab === 'diff' && diff && diffTargets && (
          <DataDiffView
            diff={diff}
            sources={diffTargets.sources}
            workspaceTables={diffTargets.workspaceTables}
            ucConnections={diffTargets.ucConnections}
            ucTables={diffTargets.ucTables}
          />
        )}

        {activeTab === 'contracts' && contracts && (
          <ContractsView contracts={contracts} />
        )}
      </div>
    </section>
  );
}

export default memo(ResultsPane);
