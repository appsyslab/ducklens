import { Head, router, usePage } from '@inertiajs/react';
import { useCallback, useEffect, useRef, useState } from 'react';
import AiAnalystDrawer from '../features/ai/AiAnalystDrawer';
import { useAiAnalyst } from '../features/ai/useAiAnalyst';
import { activeTargetToDiffTarget, useContracts } from '../features/contracts/useContracts';
import { useDashboards } from '../features/dashboards/useDashboards';
import { useDataDiff } from '../features/diff/useDataDiff';
import FileDropOverlay from '../features/filedrop/FileDropOverlay';
import { useGlobalFileDrop } from '../features/filedrop/useGlobalFileDrop';
import { useNotebooks } from '../features/notebooks/useNotebooks';
import { ResultsProvider } from '../features/results/ResultsContext';
import ResultsPane from '../features/results/ResultsPane';
import { useResultsState } from '../features/results/useResultsState';
import SourcesSidebar from '../features/sources/SourcesSidebar';
import { useSources } from '../features/sources/useSources';
import QueryLogSection from '../features/sql/QueryLogSection';
import { SqlProvider } from '../features/sql/SqlContext';
import SqlWorkspacePane from '../features/sql/SqlWorkspacePane';
import { useSqlWorkbench } from '../features/sql/useSqlWorkbench';
import StorageWidget from '../features/storage/StorageWidget';
import { useWorkspaceStorage } from '../features/storage/useWorkspaceStorage';
import TerminalDrawer from '../features/terminal/TerminalDrawer';
import WorkbenchAssetsSection from '../features/workbench/WorkbenchAssetsSection';
import WorkbenchHeader from '../features/workbench/WorkbenchHeader';
import WorkbenchModals from '../features/workbench/WorkbenchModals';
import { useWorkbenchTheme } from '../features/workbench/useWorkbenchTheme';
import { parseStoredParams, syncParamsWithSql } from '../lib/sqlParams';
import type {
  CloudContext,
  DataSource,
  Notebook,
  QueryResult,
  SourceWarning,
  User,
  Visualization,
  WorkbenchPageProps,
  Workspace,
} from '../types';

export default function Workbench({
  workspaces: initialWorkspaces,
  activeWorkspace,
  sources: initialSources,
  s3Profiles: initialProfiles,
  ucConnections: initialUC,
  savedQueries: initialSavedQueries,
  visualizations: initialVisualizations,
  notebooks: initialNotebooks,
  dataDiffs: initialDataDiffs,
  contracts: initialContracts,
  history: initialHistory,
  demoPath,
  storageStats: initialStorageStats,
}: WorkbenchPageProps) {
  const { props } = usePage<{ auth?: { user?: User }; cloud?: CloudContext }>();
  const user = props.auth?.user;
  const cloud = props.cloud;

  const { dark, toggleTheme } = useWorkbenchTheme();
  const [workspaces, setWorkspaces] = useState<Workspace[]>(initialWorkspaces ?? []);
  const [showAddSource, setShowAddSource] = useState(false);
  const [showS3Modal, setShowS3Modal] = useState(false);
  const [showUCModal, setShowUCModal] = useState(false);
  const [showWorkspacesModal, setShowWorkspacesModal] = useState(false);
  const [showAiDrawer, setShowAiDrawer] = useState(false);

  const initialWorkspacesRef = useRef(initialWorkspaces);
  initialWorkspacesRef.current = initialWorkspaces;
  const isFirstWsMount = useRef(true);
  useEffect(() => {
    if (isFirstWsMount.current) {
      isFirstWsMount.current = false;
      return;
    }
    setWorkspaces(initialWorkspacesRef.current ?? []);
  }, [activeWorkspace.id]);

  // Cross-feature bridge refs to keep hook callbacks referentially stable
  const syncWarningsRef = useRef<((w?: SourceWarning[]) => void) | null>(null);
  const refreshTablesRef = useRef<((wsId?: number) => Promise<void>) | null>(null);
  const onDatasetsLoadedRef = useRef<((newSources: DataSource[]) => void) | null>(null);

  const notebooksState = useNotebooks({
    workspaceId: activeWorkspace.id,
    initialNotebooks,
  });

  const dashboardsState = useDashboards({
    workspaceId: activeWorkspace.id,
    initialVisualizations,
  });
  const diffState = useDataDiff({ workspaceId: activeWorkspace.id, initialDataDiffs });
  const contractsState = useContracts({ workspaceId: activeWorkspace.id, initialContracts });

  const resultsState = useResultsState({
    workspaceId: activeWorkspace.id,
    onSourceWarnings: useCallback((w?: SourceWarning[]) => {
      syncWarningsRef.current?.(w);
    }, []),
  });

  const storage = useWorkspaceStorage({
    workspaceId: activeWorkspace.id,
    workspaceName: activeWorkspace.name,
    initialStorageStats,
    onError: resultsState.setErrorMsg,
    onResetComplete: useCallback(() => {
      void refreshTablesRef.current?.();
    }, []),
  });

  const storageModeRef = useRef(storage.storageStats?.mode);
  storageModeRef.current = storage.storageStats?.mode;
  const refreshStorageRef = useRef(storage.refreshStorageStats);
  refreshStorageRef.current = storage.refreshStorageStats;

  const sourcesState = useSources({
    workspaceId: activeWorkspace.id,
    demoPath,
    initialSources,
    initialS3Profiles: initialProfiles,
    initialUCConnections: initialUC,
    onError: resultsState.setErrorMsg,
    onDatasetsLoaded: useCallback((newSources: DataSource[]) => {
      onDatasetsLoadedRef.current?.(newSources);
    }, []),
    onSourceDeleted: resultsState.clearSampleForSource,
    onWorkspaceTableDropped: resultsState.clearSampleForWorkspaceTable,
    onLocalStorageMutated: useCallback(() => {
      if (storageModeRef.current === 'local') void refreshStorageRef.current();
    }, []),
  });

  syncWarningsRef.current = sourcesState.syncSourceWarnings;
  refreshTablesRef.current = sourcesState.refreshWorkspaceTables;

  const tabResultsRef = useRef(resultsState.tabResults);
  tabResultsRef.current = resultsState.tabResults;
  const activeTabRef = useRef(resultsState.activeTab);
  activeTabRef.current = resultsState.activeTab;

  const sqlState = useSqlWorkbench({
    workspaceId: activeWorkspace.id,
    initialSavedQueries,
    initialHistory,
    getActiveQueryResult: useCallback((tabId: string) => tabResultsRef.current[tabId] ?? null, []),
    onQueryResult: resultsState.setTabResult,
    onTabClosed: resultsState.removeTabResult,
    onSourceWarnings: sourcesState.syncSourceWarnings,
    onError: resultsState.setErrorMsg,
    onBeforeRun: useCallback(
      ({ focusProfile, shouldProfile }: { focusProfile?: boolean; shouldProfile: boolean }) => {
        dashboardsState.setActiveSavedViz(null);
        if (focusProfile) {
          resultsState.setActiveTab('profile');
        } else if (!(activeTabRef.current === 'profile' && shouldProfile)) {
          resultsState.setActiveTab('results');
        }
      },
      [dashboardsState.setActiveSavedViz, resultsState.setActiveTab],
    ),
    onOpenSavedQueryResult: useCallback(
      (tabId: string, parsed: QueryResult | null) => {
        dashboardsState.setActiveSavedViz(null);
        resultsState.setTabResult(tabId, parsed);
        resultsState.setActiveTab('results');
      },
      [dashboardsState.setActiveSavedViz, resultsState.setTabResult, resultsState.setActiveTab],
    ),
    onDdlExecuted: useCallback(() => {
      void sourcesState.refreshWorkspaceTables();
    }, [sourcesState.refreshWorkspaceTables]),
    onQuerySucceeded: useCallback(() => {
      if (storageModeRef.current === 'local') void refreshStorageRef.current();
    }, []),
  });

  onDatasetsLoadedRef.current = (newSources: DataSource[]) => {
    sqlState.setSql('');
    resultsState.clearForDatasetLoad(sqlState.activeSqlTabId);
    dashboardsState.setActiveSavedViz(null);
    if (newSources[0]) void resultsState.loadSample(newSources[0], 0);
  };

  const handleLogout = useCallback(() => router.post('/logout'), []);
  const openWorkspacesModal = useCallback(() => setShowWorkspacesModal(true), []);
  const closeWorkspacesModal = useCallback(() => setShowWorkspacesModal(false), []);
  const openUCModal = useCallback(() => setShowUCModal(true), []);
  const closeUCModal = useCallback(() => setShowUCModal(false), []);
  const openS3Modal = useCallback(() => setShowS3Modal(true), []);
  const closeS3Modal = useCallback(() => setShowS3Modal(false), []);
  const openAddSourceModal = useCallback(() => setShowAddSource(true), []);
  const closeAddSourceModal = useCallback(() => setShowAddSource(false), []);
  const switchWorkspace = useCallback((ws: Workspace) => { setShowWorkspacesModal(false); router.get('/workbench', { workspace: ws.id }, { preserveScroll: true }); }, []);
  const handleWorkspaceCreated = useCallback((ws: Workspace) => { setWorkspaces((prev) => [...prev, ws]); switchWorkspace(ws); }, [switchWorkspace]);
  const handleWorkspaceDeleted = useCallback((id: number) => {
    setWorkspaces((prev) => {
      const remaining = prev.filter((w) => w.id !== id);
      if (activeWorkspace.id === id && remaining[0]) switchWorkspace(remaining[0]);
      return remaining;
    });
  }, [activeWorkspace.id, switchWorkspace]);

  const openNotebook = useCallback((nb: Notebook | null) => { notebooksState.setActiveNotebook(nb); resultsState.setActiveTab('notebooks'); }, [notebooksState.setActiveNotebook, resultsState.setActiveTab]);
  const handleNewNotebook = useCallback(() => notebooksState.setActiveNotebook(null), [notebooksState.setActiveNotebook]);
  const openDataDiff = useCallback((d: Parameters<typeof diffState.loadDiff>[0]) => { diffState.loadDiff(d); resultsState.setActiveTab('diff'); }, [diffState.loadDiff, resultsState.setActiveTab]);
  const openContract = useCallback((c: Parameters<typeof contractsState.loadContract>[0]) => { contractsState.loadContract(c); resultsState.setActiveTab('contracts'); }, [contractsState.loadContract, resultsState.setActiveTab]);
  const handleGenerateContract = useCallback(async () => {
    if (!resultsState.summaryResult) return;
    const ok = await contractsState.generateFromSummary(resultsState.summaryLabel || 'data-contract', activeTargetToDiffTarget(resultsState.summaryTarget, sqlState.sql), resultsState.summaryResult);
    if (ok) resultsState.setActiveTab('contracts');
  }, [contractsState.generateFromSummary, resultsState.summaryLabel, resultsState.summaryResult, resultsState.summaryTarget, resultsState.setActiveTab, sqlState.sql]);

  const openSavedVisualization = useCallback((v: Visualization) => {
    dashboardsState.setActiveSavedViz(v);
    if (v.sql) {
      sqlState.setSql(v.sql);
      sqlState.setActiveParams(syncParamsWithSql(v.sql, parseStoredParams(v.params_json)));
    }
    resultsState.setTabResult(sqlState.activeSqlTabId, null);
    resultsState.setActiveTab('visualizations');
  }, [dashboardsState.setActiveSavedViz, sqlState.setSql, sqlState.setActiveParams, sqlState.activeSqlTabId, resultsState.setTabResult, resultsState.setActiveTab]);
  const handleRunDropPreview = useCallback((sql: string) => { sqlState.setSql(sql); void sqlState.runSQL(sql); }, [sqlState.setSql, sqlState.runSQL]);
  const handleAttachedDBCreated = useCallback((src: DataSource) => { void sourcesState.toggleAttachedDB(src); }, [sourcesState.toggleAttachedDB]);
  const fileDrop = useGlobalFileDrop({ workspaceId: activeWorkspace.id, existingSources: sourcesState.sources, onSourcesCreated: sourcesState.appendSources, onRunPreview: handleRunDropPreview, onSummarizeSource: resultsState.summarizeSource, onAttachedDBCreated: handleAttachedDBCreated, onError: resultsState.setErrorMsg });
  const handleRerunSummary = useCallback(() => resultsState.rerunSummary(sqlState.getSqlAndParams), [resultsState.rerunSummary, sqlState.getSqlAndParams]);
  const aiState = useAiAnalyst({ workspaceId: activeWorkspace.id, getActiveSql: () => sqlState.sql, getLastError: () => resultsState.errorMsg });
  const handleFixWithAI = useCallback(() => { if (!resultsState.errorMsg) return; setShowAiDrawer(true); void aiState.fixSQL(sqlState.sql, resultsState.errorMsg); }, [aiState.fixSQL, resultsState.errorMsg, sqlState.sql]);
  const showSqlConsole = !['notebooks', 'dashboard', 'diff', 'contracts'].includes(resultsState.activeTab);

  return (
    <ResultsProvider state={resultsState} activeSqlTabId={sqlState.activeSqlTabId}>
      <SqlProvider state={sqlState}>
        <Head title={`${activeWorkspace.name} — Workbench`} />
        <div className="flex h-screen flex-col cyber-bg text-slate-900 dark:text-slate-100 overflow-hidden">
          <WorkbenchHeader
            activeWorkspace={activeWorkspace}
            ucConnectionCount={sourcesState.ucConnections.length}
            s3ProfileCount={sourcesState.s3Profiles.length}
            dark={dark}
            user={user}
            cloud={cloud}
            onOpenWorkspaces={openWorkspacesModal}
            onOpenUC={openUCModal}
            onOpenS3={openS3Modal}
            onOpenAI={() => setShowAiDrawer(true)}
            onToggleTheme={toggleTheme}
            onLogout={handleLogout}
          />

          <div className="flex flex-1 min-h-0 gap-3 p-3">
            <aside className="flex w-80 shrink-0 flex-col rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel overflow-hidden shadow-xl">
              <SourcesSidebar
                sources={sourcesState.sources}
                workspaceTables={sourcesState.workspaceTables}
                loadingWorkspaceTables={sourcesState.loadingWorkspaceTables}
                storageMode={storage.storageStats?.mode ?? 'local'}
                ucConnections={sourcesState.ucConnections}
                expandedDBSources={sourcesState.expandedDBSources}
                dbTablesBySource={sourcesState.dbTablesBySource}
                loadingDBTables={sourcesState.loadingDBTables}
                dbTablesError={sourcesState.dbTablesError}
                sourceWarningsByName={sourcesState.sourceWarningsByName}
                expandedUC={sourcesState.expandedUC}
                ucTables={sourcesState.ucTables}
                loadingUC={sourcesState.loadingUC}
                sampleTarget={resultsState.sampleTarget}
                onOpenAddSource={openAddSourceModal}
                onOpenUCModal={openUCModal}
                onLoadDemoSource={sourcesState.loadDemoSource}
                onSampleSource={resultsState.loadSample}
                onSummarizeSource={resultsState.summarizeSource}
                onDeleteSource={sourcesState.deleteSource}
                onToggleAttachedDB={sourcesState.toggleAttachedDB}
                onToggleAttachedDBReadOnly={sourcesState.toggleAttachedDBReadOnly}
                onRefreshAttachedDBTables={sourcesState.refreshAttachedDBTables}
                onSampleAttachedDBTable={resultsState.loadAttachedDBTableSample}
                onSummarizeAttachedDBTable={resultsState.summarizeAttachedDBTable}
                onRefreshWorkspaceTables={sourcesState.refreshWorkspaceTables}
                onSampleWorkspaceTable={resultsState.loadWorkspaceTableSample}
                onSummarizeWorkspaceTable={resultsState.summarizeWorkspaceTable}
                onDropWorkspaceTable={sourcesState.dropWorkspaceTable}
                onToggleUCConnection={sourcesState.toggleUCConnection}
                onRefreshUCTables={sourcesState.fetchUCTables}
                onSampleUCTable={resultsState.loadUCSample}
                onSummarizeUCTable={resultsState.summarizeUCTable}
                onInsertSql={sqlState.setSql}
                assetsSection={
                  <WorkbenchAssetsSection
                    workspaceName={activeWorkspace.name}
                    notebooks={notebooksState.notebooks}
                    activeNotebookId={notebooksState.activeNotebook?.id ?? null}
                    isNotebooksTabActive={resultsState.activeTab === 'notebooks'}
                    savedQueries={sqlState.savedQueries}
                    visualizations={dashboardsState.visualizations}
                    dataDiffs={diffState.dataDiffs}
                    contracts={contractsState.contracts}
                    onOpenNotebook={openNotebook}
                    onDeleteNotebook={notebooksState.deleteNotebook}
                    onOpenSavedQuery={sqlState.openSavedQuery}
                    onDeleteSavedQuery={sqlState.deleteSavedQuery}
                    onOpenSavedVisualization={openSavedVisualization}
                    onOpenDataDiff={openDataDiff}
                    onDeleteDataDiff={diffState.deleteDiff}
                    onOpenContract={openContract}
                    onDeleteContract={contractsState.deleteContract}
                  />
                }
              />
              <StorageWidget
                storageStats={storage.storageStats}
                compacting={storage.compactingStorage}
                resetting={storage.resettingStorage}
                notice={storage.storageNotice}
                cloud={cloud}
                onCompact={storage.compactWorkspaceStorage}
                onReset={storage.resetWorkspaceStorage}
              />
              <QueryLogSection history={sqlState.history} onSelectSql={sqlState.setSql} />
            </aside>

            <main className="flex flex-1 flex-col gap-3 min-w-0 min-h-0">
              <SqlWorkspacePane
                workspaceId={activeWorkspace.id}
                visible={showSqlConsole}
                schemaMap={sourcesState.schemaMap}
                dark={dark}
                loadingSummary={resultsState.loadingSummary}
                onSummarizeSql={resultsState.summarizeCurrentSQL}
              />
              {resultsState.errorMsg && (
                <div className="shrink-0 flex items-center justify-between gap-3 rounded-xl border border-rose-500/40 bg-rose-500/15 backdrop-blur-md px-4 py-2.5 font-mono text-xs text-rose-700 dark:text-rose-200 shadow-lg">
                  <span className="min-w-0 truncate">{resultsState.errorMsg}</span>
                  <button type="button" onClick={handleFixWithAI} className="shrink-0 rounded-lg border border-cyan-500/40 bg-cyan-500/15 px-2.5 py-1 font-sans text-[11px] font-medium text-cyan-800 dark:text-cyan-200 hover:bg-cyan-500/25 cursor-pointer">Fix with AI</button>
                </div>
              )}
              <ResultsPane
                activeWorkspace={activeWorkspace}
                sourcesCount={sourcesState.sources.length}
                savedQueriesCount={sqlState.savedQueries.length}
                visualizations={dashboardsState.visualizations}
                activeSavedViz={dashboardsState.activeSavedViz}
                notebooks={notebooksState.notebooks}
                activeNotebook={notebooksState.activeNotebook}
                onVisualizationSaved={dashboardsState.handleVisualizationSaved}
                onVisualizationDeleted={dashboardsState.handleVisualizationDeleted}
                onOpenSavedVisualization={openSavedVisualization}
                onVisualizationsRefreshed={dashboardsState.setVisualizations}
                onNotebookSaved={notebooksState.handleNotebookSaved}
                onNewNotebook={handleNewNotebook}
                onRerunSummary={handleRerunSummary}
                onGenerateContract={handleGenerateContract}
                diff={diffState}
                contracts={contractsState}
                diffTargets={{ sources: sourcesState.sources, workspaceTables: sourcesState.workspaceTables, ucConnections: sourcesState.ucConnections, ucTables: sourcesState.ucTables }}
              />
            </main>
          </div>
        </div>

        <FileDropOverlay isDragging={fileDrop.isDragging} uploading={fileDrop.uploading} statusMessage={fileDrop.statusMessage} autoSummarize={fileDrop.autoSummarize} onAutoSummarizeChange={fileDrop.setAutoSummarize} />
        <WorkbenchModals
          activeWorkspace={activeWorkspace}
          workspaces={workspaces}
          demoPath={demoPath}
          s3Profiles={sourcesState.s3Profiles}
          ucConnections={sourcesState.ucConnections}
          showAddSource={showAddSource}
          showS3Modal={showS3Modal}
          showUCModal={showUCModal}
          showWorkspacesModal={showWorkspacesModal}
          onCloseAddSource={closeAddSourceModal}
          onCloseS3Modal={closeS3Modal}
          onCloseUCModal={closeUCModal}
          onCloseWorkspacesModal={closeWorkspacesModal}
          onSourcesCreated={sourcesState.appendSources}
          onS3ProfileCreated={sourcesState.addS3Profile}
          onS3ProfileDeleted={sourcesState.removeS3Profile}
          onUCConnectionCreated={sourcesState.addUCConnection}
          onUCConnectionDeleted={sourcesState.removeUCConnection}
          onSelectWorkspace={switchWorkspace}
          onWorkspaceCreated={handleWorkspaceCreated}
          onWorkspaceDeleted={handleWorkspaceDeleted}
        />
        <TerminalDrawer workspaceId={activeWorkspace.id} sources={sourcesState.sources} workspaceTables={sourcesState.workspaceTables} onRefreshTables={sourcesState.refreshWorkspaceTables} onQuerySucceeded={storage.refreshStorageStats} />
        <AiAnalystDrawer open={showAiDrawer} controller={aiState} onClose={() => setShowAiDrawer(false)} onApplySql={sqlState.setSql} onRunSql={(q) => void sqlState.runSQL(q)} />
      </SqlProvider>
    </ResultsProvider>
  );
}
