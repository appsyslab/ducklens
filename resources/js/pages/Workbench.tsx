import { Head, Link, router, usePage } from '@inertiajs/react';
import {
  Activity,
  AlertTriangle,
  BarChart3,
  BookOpen,
  Bookmark,
  BookmarkPlus,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Cloud,
  Code2,
  Cpu,
  Database,
  Download,
  FileSpreadsheet,
  FolderKanban,
  FolderOpen,
  Gauge,
  HardDrive,
  History,
  Layers,
  LayoutDashboard,
  LineChart,
  Loader2,
  Lock,
  LogOut,
  Moon,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Sparkles,
  Square,
  Sun,
  Table2,
  Terminal,
  Trash2,
  Unlock,
  Wand2,
} from 'lucide-react';
import { Suspense, lazy, useEffect, useRef, useState } from 'react';
import AddSourceModal from '../components/AddSourceModal';
import ChartView from '../components/ChartView';
import DashboardView from '../components/DashboardView';
import DataGrid from '../components/DataGrid';
import QueryProfilerView from '../components/QueryProfilerView';
import S3ProfilesModal from '../components/S3ProfilesModal';
import SqlParamsBar from '../components/SqlParamsBar';
import SqlTabBar, {
  createDefaultSqlTab,
  loadWorkspaceSqlTabs,
  saveWorkspaceSqlTabs,
} from '../components/SqlTabBar';
import SummarizeView from '../components/SummarizeView';
import UCConnectionsModal from '../components/UCConnectionsModal';
import WorkspaceTableCatalog from '../components/WorkspaceTableCatalog';
import WorkspacesModal from '../components/WorkspacesModal';
import { apiFetch, getXsrfToken } from '../lib/csrf';
import { formatDuckSQL } from '../lib/formatSql';
import {
  BUILTIN_SQL_SNIPPETS,
  isDdlStatement,
  parseStoredParams,
  syncParamsWithSql,
} from '../lib/sqlParams';

const SqlEditor = lazy(() => import('../components/SqlEditor'));
const NotebookView = lazy(() => import('../components/NotebookView'));
import type {
  AttachedDBTableInfo,
  CloudContext,
  DataSource,
  Notebook,
  QueryHistoryItem,
  QueryParam,
  QueryResult,
  S3Profile,
  SavedQuery,
  SourceWarning,
  SqlTab,
  StorageStats,
  SummaryResult,
  UCConnection,
  UCTableInfo,
  User,
  Visualization,
  WorkbenchPageProps,
  Workspace,
  WorkspaceTableInfo,
} from '../types';

type OutputTab = 'results' | 'profile' | 'sample' | 'summarize' | 'visualizations' | 'notebooks' | 'dashboard';

const ROW_LIMIT_PRESETS = [1000, 10000, 50000, 100000] as const;

type ActiveTarget =
  | { kind: 'source'; source: DataSource }
  | { kind: 'db_table'; source: DataSource; schema: string; table: string }
  | { kind: 'workspace_table'; schema: string; table: string }
  | { kind: 'uc'; conn: UCConnection; schema: string; table: string }
  | { kind: 'sql' };

function isAttachedDBSource(src: DataSource): boolean {
  return src.format === 'duckdb' || src.format === 'sqlite';
}

function isSourceReadOnly(src: DataSource): boolean {
  try {
    const parsed = JSON.parse(src.options_json || '{}') as { read_only?: boolean };
    return parsed.read_only !== false;
  } catch {
    return true;
  }
}

export default function Workbench({
  workspaces: initialWorkspaces,
  activeWorkspace,
  sources: initialSources,
  s3Profiles: initialProfiles,
  ucConnections: initialUC,
  savedQueries: initialSavedQueries,
  visualizations: initialVisualizations,
  notebooks: initialNotebooks,
  history: initialHistory,
  demoPath,
  storageStats: initialStorageStats,
}: WorkbenchPageProps) {
  const { props } = usePage<{ auth?: { user?: User }; cloud?: CloudContext }>();
  const user = props.auth?.user;
  const cloud = props.cloud;

  const [dark, setDark] = useState(true);
  const [workspaces, setWorkspaces] = useState<Workspace[]>(initialWorkspaces ?? []);
  const [sources, setSources] = useState<DataSource[]>(initialSources ?? []);
  const [s3Profiles, setS3Profiles] = useState<S3Profile[]>(initialProfiles ?? []);
  const [ucConnections, setUCConnections] = useState<UCConnection[]>(initialUC ?? []);
  const [savedQueries, setSavedQueries] = useState<SavedQuery[]>(initialSavedQueries ?? []);
  const [visualizations, setVisualizations] = useState<Visualization[]>(initialVisualizations ?? []);
  const [notebooks, setNotebooks] = useState<Notebook[]>(initialNotebooks ?? []);
  const [activeNotebook, setActiveNotebook] = useState<Notebook | null>(initialNotebooks?.[0] ?? null);
  const [history, setHistory] = useState<QueryHistoryItem[]>(initialHistory ?? []);
  const [storageStats, setStorageStats] = useState<StorageStats>(initialStorageStats);
  const [compactingStorage, setCompactingStorage] = useState(false);
  const [resettingStorage, setResettingStorage] = useState(false);
  const [storageNotice, setStorageNotice] = useState<string | null>(null);

  // Multi-tab SQL scratchpads persisted per workspace in localStorage
  const initialTabState = useRef<{ tabs: SqlTab[]; activeTabId: string } | null>(null);
  if (initialTabState.current === null) {
    initialTabState.current = loadWorkspaceSqlTabs(activeWorkspace.id);
  }
  const [sqlTabs, setSqlTabs] = useState<SqlTab[]>(initialTabState.current.tabs);
  const [activeSqlTabId, setActiveSqlTabId] = useState<string>(initialTabState.current.activeTabId);
  const [tabResults, setTabResults] = useState<Record<string, QueryResult | null>>({});
  const [tabParams, setTabParams] = useState<Record<string, QueryParam[]>>({});
  const [showSnippetsPopover, setShowSnippetsPopover] = useState(false);
  const snippetsMenuRef = useRef<HTMLDivElement | null>(null);
  const hydratedWorkspaceRef = useRef<number>(activeWorkspace.id);

  const [workspaceTables, setWorkspaceTables] = useState<WorkspaceTableInfo[]>([]);
  const [loadingWorkspaceTables, setLoadingWorkspaceTables] = useState(false);

  const [expandedDBSources, setExpandedDBSources] = useState<Record<number, boolean>>({});
  const [dbTablesBySource, setDBTablesBySource] = useState<Record<number, AttachedDBTableInfo[]>>({});
  const [loadingDBTables, setLoadingDBTables] = useState<Record<number, boolean>>({});
  const [dbTablesError, setDBTablesError] = useState<Record<number, string>>({});
  const [sourceWarningsByName, setSourceWarningsByName] = useState<Record<string, string>>({});

  function syncSourceWarnings(warnings?: SourceWarning[]) {
    if (!warnings || warnings.length === 0) {
      setSourceWarningsByName({});
      return;
    }
    const next: Record<string, string> = {};
    for (const w of warnings) {
      if (w.name) {
        next[w.name] = w.error;
      }
    }
    setSourceWarningsByName(next);
  }

  const activeSqlTab = sqlTabs.find((t) => t.id === activeSqlTabId) ?? sqlTabs[0];
  const sql = activeSqlTab?.sql ?? '';
  const queryResult = tabResults[activeSqlTabId] ?? null;
  const activeParams = syncParamsWithSql(sql, tabParams[activeSqlTabId] ?? []);

  function setActiveParams(next: QueryParam[], targetTabId = activeSqlTabId) {
    setTabParams((prev) => ({ ...prev, [targetTabId]: next }));
  }

  function setSql(nextSql: string) {
    setSqlTabs((prev) =>
      prev.map((tab) =>
        tab.id === activeSqlTabId ? { ...tab, sql: nextSql, updatedAt: Date.now() } : tab,
      ),
    );
  }

  function setQueryResult(next: QueryResult | null, targetTabId = activeSqlTabId) {
    setTabResults((prev) => ({ ...prev, [targetTabId]: next }));
  }

  function createSqlTab() {
    const nextNum = sqlTabs.length + 1;
    const nextTab = createDefaultSqlTab(nextNum);
    setSqlTabs((prev) => [...prev, nextTab]);
    setActiveSqlTabId(nextTab.id);
    setSelectedSQL('');
  }

  function selectSqlTab(tabId: string) {
    setActiveSqlTabId(tabId);
    setSelectedSQL('');
  }

  function renameSqlTab(tabId: string, title: string) {
    setSqlTabs((prev) =>
      prev.map((tab) => (tab.id === tabId ? { ...tab, title, updatedAt: Date.now() } : tab)),
    );
  }

  function closeSqlTab(tabId: string) {
    if (sqlTabs.length <= 1) return;
    const idx = sqlTabs.findIndex((t) => t.id === tabId);
    const remaining = sqlTabs.filter((t) => t.id !== tabId);
    setSqlTabs(remaining);
    setTabResults((prev) => {
      const copy = { ...prev };
      delete copy[tabId];
      return copy;
    });
    if (activeSqlTabId === tabId) {
      const fallback = remaining[Math.max(0, idx - 1)] ?? remaining[0];
      setActiveSqlTabId(fallback.id);
      setSelectedSQL('');
    }
  }

  // Sync local state when switching workspaces via Inertia navigation
  useEffect(() => {
    setWorkspaces(initialWorkspaces ?? []);
    setSources(initialSources ?? []);
    setSavedQueries(initialSavedQueries ?? []);
    setVisualizations(initialVisualizations ?? []);
    setNotebooks(initialNotebooks ?? []);
    setActiveNotebook(initialNotebooks?.[0] ?? null);
    setHistory(initialHistory ?? []);
    setStorageStats(initialStorageStats);
    setStorageNotice(null);
    const loaded = loadWorkspaceSqlTabs(activeWorkspace.id);
    hydratedWorkspaceRef.current = activeWorkspace.id;
    setSqlTabs(loaded.tabs);
    setActiveSqlTabId(loaded.activeTabId);
    setTabResults({});
    setTabParams({});
    setShowSnippetsPopover(false);
    setSelectedSQL('');
    setSampleResult(null);
    setSummaryResult(null);
    setActiveSavedViz(null);
    setSampleTarget(null);
    setSourceWarningsByName({});
    setErrorMsg(null);
    void refreshWorkspaceTables(activeWorkspace.id);
  }, [activeWorkspace.id]);

  // Debounced autosave of SQL tabs for the active workspace
  useEffect(() => {
    if (hydratedWorkspaceRef.current !== activeWorkspace.id) return;
    const timer = window.setTimeout(() => {
      saveWorkspaceSqlTabs(activeWorkspace.id, sqlTabs, activeSqlTabId);
    }, 250);
    return () => window.clearTimeout(timer);
  }, [activeWorkspace.id, sqlTabs, activeSqlTabId]);

  // UC explorer state per connection id
  const [expandedUC, setExpandedUC] = useState<Record<number, boolean>>({});
  const [ucTables, setUCTables] = useState<Record<number, UCTableInfo[]>>({});
  const [loadingUC, setLoadingUC] = useState<Record<number, boolean>>({});

  const [sampleTarget, setSampleTarget] = useState<ActiveTarget | null>(null);
  const [summaryTarget, setSummaryTarget] = useState<ActiveTarget>({ kind: 'sql' });
  const [activeSavedViz, setActiveSavedViz] = useState<Visualization | null>(null);

  const [selectedSQL, setSelectedSQL] = useState('');
  const [schemaMap, setSchemaMap] = useState<Record<string, string[]>>({});
  const [activeQueryID, setActiveQueryID] = useState<string | null>(null);
  const [profileEnabled, setProfileEnabled] = useState(false);

  const [activeTab, setActiveTab] = useState<OutputTab>('results');
  const [maxRows, setMaxRows] = useState<number>(1000);
  const [sampleResult, setSampleResult] = useState<QueryResult | null>(null);
  const [sampleOffset, setSampleOffset] = useState(0);
  const [summaryResult, setSummaryResult] = useState<SummaryResult | null>(null);
  const [samplePercent, setSamplePercent] = useState(100);

  const [runningSQL, setRunningSQL] = useState(false);
  const [loadingSample, setLoadingSample] = useState(false);
  const [loadingSummary, setLoadingSummary] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [showAddSource, setShowAddSource] = useState(false);
  const [showS3Modal, setShowS3Modal] = useState(false);
  const [showUCModal, setShowUCModal] = useState(false);
  const [showWorkspacesModal, setShowWorkspacesModal] = useState(false);

  const [showSaveQueryForm, setShowSaveQueryForm] = useState(false);
  const [saveQueryName, setSaveQueryName] = useState('');
  const [savingQuery, setSavingQuery] = useState(false);

  useEffect(() => {
    setDark(document.documentElement.classList.contains('dark'));
  }, []);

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

  useEffect(() => {
    if (sources.length === 0 && workspaceTables.length === 0) {
      setSchemaMap({});
      return;
    }
    void apiFetch<{ tables?: Record<string, string[]> }>(
      `/schema?workspace_id=${activeWorkspace.id}`,
    ).then((res) => {
      if (res.ok && res.data.tables) {
        setSchemaMap(res.data.tables);
      }
    });
  }, [sources, activeWorkspace.id, workspaceTables]);

  function toggleTheme() {
    const next = !dark;
    setDark(next);
    document.documentElement.classList.toggle('dark', next);
    try {
      localStorage.setItem('duckdb-query-theme', next ? 'dark' : 'light');
    } catch {
      // ignore storage errors
    }
  }

  function resetEditorAndPanes() {
    setSql('');
    setQueryResult(null);
    setSummaryResult(null);
    setActiveSavedViz(null);
    setErrorMsg(null);
  }

  function handleDatasetsLoaded(newSources: DataSource[]) {
    setSources((prev) => [...prev, ...newSources]);
    resetEditorAndPanes();
    if (newSources[0]) {
      void loadSample(newSources[0], 0);
    }
  }

  async function runSQL(
    sqlToRun = sql,
    options?: { forceProfile?: boolean; focusProfile?: boolean },
  ) {
    if (!sqlToRun.trim()) return;
    const targetTabId = activeSqlTabId;
    const shouldProfile = options?.forceProfile ?? profileEnabled;
    const qid = `q_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
    setActiveQueryID(qid);
    setRunningSQL(true);
    setErrorMsg(null);
    setActiveSavedViz(null);
    if (options?.focusProfile) {
      setActiveTab('profile');
    } else if (!(activeTab === 'profile' && shouldProfile)) {
      setActiveTab('results');
    }

    const res = await apiFetch<{
      result?: QueryResult;
      history?: QueryHistoryItem;
      error?: string;
    }>('/queries/execute', {
      method: 'POST',
      body: JSON.stringify({
        workspace_id: activeWorkspace.id,
        query_id: qid,
        sql: sqlToRun,
        params: activeParams,
        max_rows: maxRows,
        profile: shouldProfile,
      }),
    });

    setRunningSQL(false);
    setActiveQueryID(null);

    if (res.data.history) {
      setHistory((prev) => [res.data.history!, ...prev].slice(0, 25));
    }

    if (!res.ok || !res.data.result) {
      setErrorMsg(res.data.error ?? 'Query failed.');
      return;
    }

    setQueryResult(res.data.result, targetTabId);
    syncSourceWarnings(res.data.result.source_warnings);
    if (storageStats?.mode === 'local') {
      void refreshStorageStats();
    }
    if (isDdlStatement(sqlToRun)) {
      void refreshWorkspaceTables();
    }
  }

  async function refreshWorkspaceTables(wsId = activeWorkspace.id) {
    setLoadingWorkspaceTables(true);
    const res = await apiFetch<{ tables?: WorkspaceTableInfo[]; error?: string }>(
      `/workspaces/${wsId}/tables`,
    );
    setLoadingWorkspaceTables(false);
    if (res.ok && res.data.tables) {
      setWorkspaceTables(res.data.tables);
    }
  }

  async function loadWorkspaceTableSample(tbl: WorkspaceTableInfo, offset = 0) {
    setSampleTarget({ kind: 'workspace_table', schema: tbl.schema, table: tbl.name });
    setSampleOffset(offset);
    setLoadingSample(true);
    setErrorMsg(null);
    setActiveTab('sample');

    const qs = new URLSearchParams({
      schema: tbl.schema,
      table: tbl.name,
      limit: '100',
      offset: String(offset),
    });
    const res = await apiFetch<QueryResult & { error?: string }>(
      `/workspaces/${activeWorkspace.id}/tables/sample?${qs.toString()}`,
    );

    setLoadingSample(false);
    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Could not sample ${tbl.schema}.${tbl.name}.`);
      return;
    }
    setSampleResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function summarizeWorkspaceTable(tbl: WorkspaceTableInfo, pct = samplePercent) {
    setSummaryTarget({ kind: 'workspace_table', schema: tbl.schema, table: tbl.name });
    setLoadingSummary(true);
    setErrorMsg(null);
    setActiveTab('summarize');

    const res = await apiFetch<SummaryResult & { error?: string }>(
      `/workspaces/${activeWorkspace.id}/tables/summarize`,
      {
        method: 'POST',
        body: JSON.stringify({
          schema: tbl.schema,
          table: tbl.name,
          sample_percent: pct,
        }),
      },
    );

    setLoadingSummary(false);
    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Could not summarize ${tbl.schema}.${tbl.name}.`);
      return;
    }
    setSummaryResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function dropWorkspaceTable(tbl: WorkspaceTableInfo) {
    const label = tbl.schema === 'main' ? tbl.name : `${tbl.schema}.${tbl.name}`;
    const kind = tbl.type === 'VIEW' ? 'view' : 'table';
    if (!window.confirm(`Drop ${kind} "${label}" from this workspace? This action cannot be undone.`)) {
      return;
    }

    setErrorMsg(null);
    const qs = new URLSearchParams({
      schema: tbl.schema,
      table: tbl.name,
      type: tbl.type,
    });
    const res = await apiFetch<{ dropped?: boolean; error?: string }>(
      `/workspaces/${activeWorkspace.id}/tables?${qs.toString()}`,
      { method: 'DELETE' },
    );

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Could not drop ${label}.`);
      return;
    }

    if (
      sampleTarget?.kind === 'workspace_table' &&
      sampleTarget.schema === tbl.schema &&
      sampleTarget.table === tbl.name
    ) {
      setSampleTarget(null);
      setSampleResult(null);
    }
    void refreshWorkspaceTables();
    if (storageStats?.mode === 'local') {
      void refreshStorageStats();
    }
  }

  function insertWorkspaceTableSelect(tbl: WorkspaceTableInfo) {
    const ref =
      tbl.schema === 'main' ? `"${tbl.name}"` : `"${tbl.schema}"."${tbl.name}"`;
    setSql(`SELECT *\nFROM ${ref}\nLIMIT 100;`);
  }

  function formatStorageBytes(bytes: number): string {
    if (!bytes || bytes <= 0) return '0 B';
    const kb = 1024;
    const mb = kb * 1024;
    const gb = mb * 1024;
    if (bytes >= gb) return `${(bytes / gb).toFixed(2)} GB`;
    if (bytes >= mb) return `${(bytes / mb).toFixed(1)} MB`;
    if (bytes >= kb) return `${(bytes / kb).toFixed(1)} KB`;
    return `${bytes} B`;
  }

  async function refreshStorageStats() {
    const res = await apiFetch<StorageStats>(`/workspaces/${activeWorkspace.id}/storage`);
    if (res.ok) {
      setStorageStats(res.data);
    }
  }

  async function compactWorkspaceStorage() {
    setCompactingStorage(true);
    setStorageNotice(null);
    setErrorMsg(null);
    const res = await apiFetch<StorageStats & { error?: string }>(
      `/workspaces/${activeWorkspace.id}/storage/compact`,
      { method: 'POST' },
    );
    setCompactingStorage(false);
    if (!res.ok) {
      setErrorMsg(res.data.error ?? 'Failed to compact workspace database.');
      return;
    }
    setStorageStats(res.data);
    setStorageNotice('Compacted workspace DB (CHECKPOINT / VACUUM).');
  }

  async function resetWorkspaceStorage() {
    if (
      !window.confirm(
        `Reset local DuckDB database for "${activeWorkspace.name}"? Any tables created with CREATE TABLE in this workspace will be removed. Registered datasets and saved queries are not affected.`,
      )
    ) {
      return;
    }
    setResettingStorage(true);
    setStorageNotice(null);
    setErrorMsg(null);
    const res = await apiFetch<StorageStats & { error?: string }>(
      `/workspaces/${activeWorkspace.id}/storage/reset`,
      { method: 'POST' },
    );
    setResettingStorage(false);
    if (!res.ok) {
      setErrorMsg(res.data.error ?? 'Failed to reset workspace database.');
      return;
    }
    setStorageStats(res.data);
    setStorageNotice('Workspace DB reset to 0 B.');
    void refreshWorkspaceTables();
  }

  async function saveCurrentQuery() {
    if (!saveQueryName.trim() || !sql.trim()) return;
    setSavingQuery(true);
    setErrorMsg(null);

    const snapshot = queryResult
      ? JSON.stringify({
          ...queryResult,
          rows: queryResult.rows.slice(0, 100),
        })
      : '';

    const res = await apiFetch<SavedQuery & { message?: string }>(
      `/workspaces/${activeWorkspace.id}/saved-queries`,
      {
        method: 'POST',
        body: JSON.stringify({
          name: saveQueryName.trim(),
          sql,
          params_json: JSON.stringify(activeParams),
          result_snapshot_json: snapshot,
        }),
      },
    );

    setSavingQuery(false);
    if (!res.ok) {
      setErrorMsg(res.data.message ?? 'Failed to save query to workspace.');
      return;
    }

    setSavedQueries((prev) => [res.data, ...prev]);
    setSaveQueryName('');
    setShowSaveQueryForm(false);
  }

  function openSavedQuery(sq: SavedQuery) {
    setSql(sq.sql);
    setActiveParams(syncParamsWithSql(sq.sql, parseStoredParams(sq.params_json)));
    setErrorMsg(null);
    setActiveSavedViz(null);
    if (sq.result_snapshot_json) {
      try {
        const parsed = JSON.parse(sq.result_snapshot_json) as QueryResult;
        setQueryResult(parsed);
        setActiveTab('results');
        return;
      } catch {
        // ignore invalid snapshot
      }
    }
    setQueryResult(null);
    setActiveTab('results');
  }

  async function deleteSavedQuery(id: number) {
    const res = await apiFetch(`/saved-queries/${id}`, { method: 'DELETE' });
    if (res.ok) {
      setSavedQueries((prev) => prev.filter((q) => q.id !== id));
    }
  }

  function openSavedVisualization(v: Visualization) {
    setActiveSavedViz(v);
    if (v.sql) {
      setSql(v.sql);
      setActiveParams(syncParamsWithSql(v.sql, parseStoredParams(v.params_json)));
    }
    setQueryResult(null);
    setActiveTab('visualizations');
  }

  function openNotebook(nb: Notebook | null) {
    setActiveNotebook(nb);
    setActiveTab('notebooks');
  }

  async function deleteNotebook(id: number) {
    const res = await apiFetch(`/notebooks/${id}`, { method: 'DELETE' });
    if (res.ok) {
      setNotebooks((prev) => prev.filter((n) => n.id !== id));
      if (activeNotebook?.id === id) setActiveNotebook(null);
    }
  }

  async function loadSample(source: DataSource, offset = 0) {
    setSampleTarget({ kind: 'source', source });
    setSampleOffset(offset);
    setLoadingSample(true);
    setErrorMsg(null);
    setActiveTab('sample');

    const res = await apiFetch<QueryResult & { error?: string }>(
      `/sources/${source.id}/sample?limit=100&offset=${offset}`,
    );

    setLoadingSample(false);

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Failed to sample "${source.name}".`);
      return;
    }

    setSampleResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function loadUCSample(conn: UCConnection, schema: string, table: string, offset = 0) {
    setSampleTarget({ kind: 'uc', conn, schema, table });
    setSampleOffset(offset);
    setLoadingSample(true);
    setErrorMsg(null);
    setActiveTab('sample');

    const params = new URLSearchParams({
      schema,
      table,
      limit: '100',
      offset: String(offset),
    });
    const res = await apiFetch<QueryResult & { error?: string }>(
      `/uc-connections/${conn.id}/sample?${params.toString()}`,
    );

    setLoadingSample(false);

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Failed to sample ${conn.name}.${schema}.${table}.`);
      return;
    }

    setSampleResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function summarizeSource(source: DataSource, pct = samplePercent) {
    setSummaryTarget({ kind: 'source', source });
    setLoadingSummary(true);
    setErrorMsg(null);
    setActiveTab('summarize');

    const res = await apiFetch<SummaryResult & { error?: string }>(
      `/sources/${source.id}/summarize`,
      {
        method: 'POST',
        body: JSON.stringify({ sample_percent: pct }),
      },
    );

    setLoadingSummary(false);

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Failed to summarize "${source.name}".`);
      return;
    }

    setSummaryResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function summarizeUCTable(conn: UCConnection, schema: string, table: string, pct = samplePercent) {
    setSummaryTarget({ kind: 'uc', conn, schema, table });
    setLoadingSummary(true);
    setErrorMsg(null);
    setActiveTab('summarize');

    const res = await apiFetch<SummaryResult & { error?: string }>(
      `/uc-connections/${conn.id}/summarize`,
      {
        method: 'POST',
        body: JSON.stringify({ schema, table, sample_percent: pct }),
      },
    );

    setLoadingSummary(false);

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Failed to summarize ${conn.name}.${schema}.${table}.`);
      return;
    }

    setSummaryResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function summarizeCurrentSQL(pct = samplePercent) {
    if (!sql.trim()) return;
    setSummaryTarget({ kind: 'sql' });
    setLoadingSummary(true);
    setErrorMsg(null);
    setActiveTab('summarize');

    const res = await apiFetch<SummaryResult & { error?: string }>('/queries/summarize', {
      method: 'POST',
      body: JSON.stringify({
        workspace_id: activeWorkspace.id,
        sql,
        params: activeParams,
        sample_percent: pct,
      }),
    });

    setLoadingSummary(false);

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? 'Failed to summarize SQL query.');
      return;
    }

    setSummaryResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function fetchUCTables(conn: UCConnection) {
    setLoadingUC((prev) => ({ ...prev, [conn.id]: true }));
    setErrorMsg(null);

    const res = await apiFetch<{ tables?: UCTableInfo[]; error?: string }>(
      `/uc-connections/${conn.id}/tables`,
    );

    setLoadingUC((prev) => ({ ...prev, [conn.id]: false }));

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Failed to load tables for Unity Catalog "${conn.name}".`);
      return;
    }

    setUCTables((prev) => ({ ...prev, [conn.id]: res.data.tables ?? [] }));
    setExpandedUC((prev) => ({ ...prev, [conn.id]: true }));
  }

  function toggleUCConnection(conn: UCConnection) {
    const isOpen = !!expandedUC[conn.id];
    if (isOpen) {
      setExpandedUC((prev) => ({ ...prev, [conn.id]: false }));
      return;
    }
    setExpandedUC((prev) => ({ ...prev, [conn.id]: true }));
    if (!ucTables[conn.id]) {
      void fetchUCTables(conn);
    }
  }

  async function cancelActiveQuery() {
    if (!activeQueryID) return;
    await apiFetch('/queries/cancel', {
      method: 'POST',
      body: JSON.stringify({ query_id: activeQueryID }),
    });
  }

  async function exportQuery(format: 'csv' | 'json' | 'parquet') {
    if (!sql.trim()) return;
    setErrorMsg(null);

    const res = await fetch('/queries/export', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-XSRF-TOKEN': getXsrfToken(),
      },
      credentials: 'same-origin',
      body: JSON.stringify({
        workspace_id: activeWorkspace.id,
        sql,
        params: activeParams,
        format,
      }),
    });

    if (!res.ok) {
      const errData = (await res.json().catch(() => ({}))) as { error?: string };
      setErrorMsg(errData.error ?? 'Export failed.');
      return;
    }

    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `duckdb-export.${format}`;
    a.click();
    URL.revokeObjectURL(url);
  }

  async function deleteSource(source: DataSource) {
    const res = await apiFetch(`/sources/${source.id}`, { method: 'DELETE' });
    if (res.ok) {
      setSources((prev) => prev.filter((s) => s.id !== source.id));
      if (sampleTarget?.kind === 'source' && sampleTarget.source.id === source.id) {
        setSampleTarget(null);
        setSampleResult(null);
      }
    }
  }

  async function loadDemoSource() {
    setErrorMsg(null);
    const res = await apiFetch<DataSource & { message?: string }>('/sources', {
      method: 'POST',
      body: JSON.stringify({
        workspace_id: activeWorkspace.id,
        name: 'demo_sales',
        path: demoPath,
        source_type: 'local',
        format: 'csv',
      }),
    });
    if (res.ok) {
      handleDatasetsLoaded([res.data]);
    } else {
      setErrorMsg(res.data.message ?? 'Could not register demo dataset.');
    }
  }

  async function refreshAttachedDBTables(src: DataSource) {
    setLoadingDBTables((prev) => ({ ...prev, [src.id]: true }));
    setDBTablesError((prev) => ({ ...prev, [src.id]: '' }));
    const res = await apiFetch<{ tables?: AttachedDBTableInfo[]; error?: string }>(
      `/sources/${src.id}/tables`,
    );
    setLoadingDBTables((prev) => ({ ...prev, [src.id]: false }));
    if (!res.ok || res.data.error) {
      setDBTablesError((prev) => ({
        ...prev,
        [src.id]: res.data.error ?? `Could not list tables in ${src.name}.`,
      }));
      return;
    }
    setDBTablesBySource((prev) => ({ ...prev, [src.id]: res.data.tables ?? [] }));
  }

  async function toggleAttachedDB(src: DataSource) {
    const nextOpen = !expandedDBSources[src.id];
    setExpandedDBSources((prev) => ({ ...prev, [src.id]: nextOpen }));
    if (nextOpen && !dbTablesBySource[src.id] && !loadingDBTables[src.id]) {
      await refreshAttachedDBTables(src);
    }
  }

  async function toggleAttachedDBReadOnly(src: DataSource) {
    const currentRO = isSourceReadOnly(src);
    setErrorMsg(null);
    const res = await apiFetch<DataSource & { message?: string; errors?: Record<string, string | string[]> }>(
      `/sources/${src.id}`,
      {
        method: 'PATCH',
        body: JSON.stringify({ read_only: !currentRO }),
      },
    );
    if (!res.ok) {
      const firstErr = res.data.errors ? Object.values(res.data.errors)[0] : null;
      const msg = Array.isArray(firstErr)
        ? firstErr[0]
        : firstErr ?? res.data.message ?? 'Could not update database access mode.';
      setErrorMsg(msg);
      return;
    }
    setSources((prev) => prev.map((s) => (s.id === src.id ? res.data : s)));
  }

  async function loadAttachedDBTableSample(
    src: DataSource,
    tbl: AttachedDBTableInfo,
    offset = 0,
  ) {
    setSampleTarget({ kind: 'db_table', source: src, schema: tbl.schema, table: tbl.name });
    setSampleOffset(offset);
    setLoadingSample(true);
    setErrorMsg(null);
    setActiveTab('sample');

    const qs = new URLSearchParams({
      schema: tbl.schema,
      table: tbl.name,
      limit: '100',
      offset: String(offset),
    });
    const res = await apiFetch<QueryResult & { error?: string }>(
      `/sources/${src.id}/tables/sample?${qs.toString()}`,
    );
    setLoadingSample(false);
    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Could not sample ${src.name}.${tbl.name}.`);
      return;
    }
    setSampleResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  async function summarizeAttachedDBTable(
    src: DataSource,
    tbl: AttachedDBTableInfo,
    pct = samplePercent,
  ) {
    setSummaryTarget({ kind: 'db_table', source: src, schema: tbl.schema, table: tbl.name });
    setLoadingSummary(true);
    setErrorMsg(null);
    setActiveTab('summarize');

    const res = await apiFetch<SummaryResult & { error?: string }>(
      `/sources/${src.id}/tables/summarize`,
      {
        method: 'POST',
        body: JSON.stringify({
          schema: tbl.schema,
          table: tbl.name,
          sample_percent: pct,
        }),
      },
    );
    setLoadingSummary(false);
    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Could not summarize ${src.name}.${tbl.name}.`);
      return;
    }
    setSummaryResult(res.data);
    syncSourceWarnings(res.data.source_warnings);
  }

  function insertAttachedDBTableSelect(src: DataSource, tbl: AttachedDBTableInfo) {
    const ref =
      tbl.schema && tbl.schema !== 'main'
        ? `"${src.name}"."${tbl.schema}"."${tbl.name}"`
        : `"${src.name}"."${tbl.name}"`;
    setSql(`SELECT *\nFROM ${ref}\nLIMIT 100;`);
  }

  function rerunSummary() {
    if (summaryTarget.kind === 'source') {
      void summarizeSource(summaryTarget.source, samplePercent);
    } else if (summaryTarget.kind === 'db_table') {
      void summarizeAttachedDBTable(
        summaryTarget.source,
        { schema: summaryTarget.schema, name: summaryTarget.table, type: 'TABLE', columns: [] },
        samplePercent,
      );
    } else if (summaryTarget.kind === 'workspace_table') {
      void summarizeWorkspaceTable(
        { schema: summaryTarget.schema, name: summaryTarget.table, type: 'TABLE', columns: [] },
        samplePercent,
      );
    } else if (summaryTarget.kind === 'uc') {
      void summarizeUCTable(summaryTarget.conn, summaryTarget.schema, summaryTarget.table, samplePercent);
    } else {
      void summarizeCurrentSQL(samplePercent);
    }
  }

  function pageSample(nextOffset: number) {
    if (!sampleTarget) return;
    if (sampleTarget.kind === 'source') {
      void loadSample(sampleTarget.source, nextOffset);
    } else if (sampleTarget.kind === 'db_table') {
      void loadAttachedDBTableSample(
        sampleTarget.source,
        { schema: sampleTarget.schema, name: sampleTarget.table, type: 'TABLE', columns: [] },
        nextOffset,
      );
    } else if (sampleTarget.kind === 'workspace_table') {
      void loadWorkspaceTableSample(
        { schema: sampleTarget.schema, name: sampleTarget.table, type: 'TABLE', columns: [] },
        nextOffset,
      );
    } else if (sampleTarget.kind === 'uc') {
      void loadUCSample(sampleTarget.conn, sampleTarget.schema, sampleTarget.table, nextOffset);
    }
  }

  function switchWorkspace(ws: Workspace) {
    setShowWorkspacesModal(false);
    router.get('/workbench', { workspace: ws.id }, { preserveScroll: true });
  }

  const sampleLabel =
    sampleTarget?.kind === 'source'
      ? sampleTarget.source.name
      : sampleTarget?.kind === 'db_table'
        ? sampleTarget.schema === 'main'
          ? `${sampleTarget.source.name}.${sampleTarget.table}`
          : `${sampleTarget.source.name}.${sampleTarget.schema}.${sampleTarget.table}`
        : sampleTarget?.kind === 'workspace_table'
          ? sampleTarget.schema === 'main'
            ? sampleTarget.table
            : `${sampleTarget.schema}.${sampleTarget.table}`
          : sampleTarget?.kind === 'uc'
            ? `${sampleTarget.conn.name}.${sampleTarget.schema}.${sampleTarget.table}`
            : '';

  const summaryLabel =
    summaryTarget.kind === 'source'
      ? summaryTarget.source.name
      : summaryTarget.kind === 'db_table'
        ? summaryTarget.schema === 'main'
          ? `${summaryTarget.source.name}.${summaryTarget.table}`
          : `${summaryTarget.source.name}.${summaryTarget.schema}.${summaryTarget.table}`
        : summaryTarget.kind === 'workspace_table'
          ? summaryTarget.schema === 'main'
            ? summaryTarget.table
            : `${summaryTarget.schema}.${summaryTarget.table}`
          : summaryTarget.kind === 'uc'
            ? `${summaryTarget.conn.name}.${summaryTarget.schema}.${summaryTarget.table}`
            : 'SQL Query';

  return (
    <>
      <Head title={`${activeWorkspace.name} — Workbench`} />
      <div className="flex h-screen flex-col cyber-bg text-slate-900 dark:text-slate-100 overflow-hidden">
        {/* Futuristic Top Command Bar */}
        <header className="flex h-13 shrink-0 items-center justify-between border-b border-slate-200/80 dark:border-white/[0.08] glass-panel px-4 z-20">
          <div className="flex items-center gap-3">
            <Link
              href="/"
              className="flex items-center gap-2.5 group"
              title="Back to DuckLens Home"
            >
              <div className="h-8 w-8 rounded-xl bg-gradient-to-br from-cyan-400 via-sky-500 to-indigo-600 flex items-center justify-center text-slate-950 shadow-[0_0_20px_rgba(34,211,238,0.4)] group-hover:scale-105 transition">
                <Cpu className="h-4.5 w-4.5" />
              </div>
              <span className="font-display text-sm font-bold tracking-tight text-slate-900 dark:text-white">
                Duck<span className="text-cyan-600 dark:text-cyan-400">Lens</span>
              </span>
            </Link>
            <div className="flex items-center gap-2.5">

              <span className="text-slate-300 dark:text-white/15">/</span>

              {/* Active Workspace Switcher */}
              <button
                type="button"
                onClick={() => setShowWorkspacesModal(true)}
                className="inline-flex items-center gap-1.5 rounded-xl border border-indigo-500/35 bg-indigo-500/10 hover:bg-indigo-500/20 px-2.5 py-1 text-xs font-semibold text-indigo-700 dark:text-indigo-200 transition cursor-pointer"
              >
                <FolderKanban className="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
                <span className="max-w-[160px] truncate">{activeWorkspace.name}</span>
                <ChevronDown className="h-3 w-3 opacity-70" />
              </button>

              <span className="hidden lg:inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 font-mono text-[10px] font-medium text-emerald-600 dark:text-emerald-300">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400 animate-pulse" />
                ENGINE ONLINE
              </span>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setShowUCModal(true)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-orange-500/30 bg-orange-500/10 hover:bg-orange-500/20 px-3 py-1.5 text-xs font-medium text-orange-700 dark:text-orange-300 transition cursor-pointer"
            >
              <Layers className="h-3.5 w-3.5 text-orange-500 dark:text-orange-400" />
              Unity Catalog
              {ucConnections.length > 0 && (
                <span className="rounded-full bg-orange-500/20 px-1.5 font-mono text-[10px]">
                  {ucConnections.length}
                </span>
              )}
            </button>

            <button
              type="button"
              onClick={() => setShowS3Modal(true)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] hover:bg-white dark:hover:bg-white/[0.08] px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 transition cursor-pointer"
            >
              <Cloud className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
              S3 Secrets
              {s3Profiles.length > 0 && (
                <span className="rounded-full bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 px-1.5 font-mono text-[10px]">
                  {s3Profiles.length}
                </span>
              )}
            </button>

            <Link
              href="/admin/observability"
              title="OpenTelemetry & Observability"
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] hover:bg-white dark:hover:bg-white/[0.08] px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 transition"
            >
              <Activity className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400" />
              <span className="hidden sm:inline">Observability</span>
            </Link>

            <button
              type="button"
              onClick={toggleTheme}
              title="Toggle theme"
              className="rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] p-1.5 text-slate-600 dark:text-slate-300 hover:bg-white dark:hover:bg-white/[0.08] cursor-pointer"
            >
              {dark ? <Sun className="h-4 w-4 text-amber-400" /> : <Moon className="h-4 w-4 text-indigo-600" />}
            </button>

            <div className="h-4 w-px bg-slate-300 dark:bg-white/10 mx-1" />

            {cloud && (
              <div className="hidden lg:flex items-center gap-1.5 mr-1">
                {cloud.org_name && (
                  <span className="inline-flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-indigo-700 dark:text-indigo-300">
                    {cloud.org_name}
                    {cloud.plan && (
                      <span className="rounded bg-indigo-500/20 px-1 text-[9px] uppercase">
                        {cloud.plan}
                      </span>
                    )}
                  </span>
                )}
                {cloud.team_url && (
                  <a
                    href={cloud.team_url}
                    className="rounded-lg px-2 py-1 text-xs font-medium text-slate-600 dark:text-slate-300 hover:bg-slate-200/70 dark:hover:bg-white/10 transition"
                  >
                    Team
                  </a>
                )}
                {cloud.billing_url && (
                  <a
                    href={cloud.billing_url}
                    className="rounded-lg px-2 py-1 text-xs font-medium text-slate-600 dark:text-slate-300 hover:bg-slate-200/70 dark:hover:bg-white/10 transition"
                  >
                    Billing
                  </a>
                )}
              </div>
            )}

            <span className="text-xs font-medium text-slate-600 dark:text-slate-300 hidden md:inline">
              {user?.name ?? user?.email}
            </span>
            <button
              type="button"
              onClick={() => router.post('/logout')}
              title="Sign out"
              className="inline-flex items-center gap-1 rounded-xl px-2.5 py-1.5 text-xs text-slate-500 dark:text-slate-400 hover:bg-rose-500/10 hover:text-rose-500 dark:hover:text-rose-400 transition cursor-pointer"
            >
              <LogOut className="h-3.5 w-3.5" />
            </button>
          </div>
        </header>

        {/* Main Cockpit Grid */}
        <div className="flex flex-1 min-h-0 gap-3 p-3">
          {/* Left Glass Sidebar */}
          <aside className="flex w-80 shrink-0 flex-col rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel overflow-hidden shadow-xl">
            <div className="flex-1 overflow-auto divide-y divide-slate-200/70 dark:divide-white/[0.07]">
              {/* Section 1: Local, ZIP & S3 Sources */}
              <div className="p-3">
                <div className="flex items-center justify-between mb-2.5">
                  <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-cyan-400/80">
                    Datasets ({sources.length})
                  </span>
                  <button
                    type="button"
                    onClick={() => setShowAddSource(true)}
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
                        onClick={loadDemoSource}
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
                              onClick={() =>
                                isDB ? void toggleAttachedDB(src) : void loadSample(src, 0)
                              }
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
                                  onClick={() => void toggleAttachedDB(src)}
                                  className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-emerald-400 hover:text-emerald-600 dark:hover:text-emerald-300 cursor-pointer"
                                >
                                  {isExpanded ? 'Hide Tables' : 'Tables'}
                                </button>
                                <button
                                  type="button"
                                  onClick={() => void toggleAttachedDBReadOnly(src)}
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
                                    onClick={() => void refreshAttachedDBTables(src)}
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
                                  onClick={() => void deleteSource(src)}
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
                                    <p className="py-1 text-[10px] text-rose-400">
                                      {dbTablesError[src.id]}
                                    </p>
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
                                              onClick={() =>
                                                void loadAttachedDBTableSample(src, tbl, 0)
                                              }
                                              className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] font-medium text-slate-600 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-400 cursor-pointer"
                                            >
                                              Sample
                                            </button>
                                            <button
                                              type="button"
                                              onClick={() =>
                                                void summarizeAttachedDBTable(src, tbl)
                                              }
                                              className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] font-medium text-slate-600 dark:text-slate-300 hover:border-amber-400 hover:text-amber-400 cursor-pointer"
                                            >
                                              Summarize
                                            </button>
                                            <button
                                              type="button"
                                              onClick={() => insertAttachedDBTableSelect(src, tbl)}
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
                                onClick={() => void loadSample(src, 0)}
                                className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-600 dark:hover:text-cyan-300 cursor-pointer"
                              >
                                Sample
                              </button>
                              <button
                                type="button"
                                onClick={() => void summarizeSource(src)}
                                className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-amber-400 hover:text-amber-600 dark:hover:text-amber-300 cursor-pointer"
                              >
                                Summarize
                              </button>
                              <button
                                type="button"
                                onClick={() => setSql(`SELECT *\nFROM "${src.name}"\nLIMIT 100;`)}
                                className="rounded-md border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-0.5 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                              >
                                SQL
                              </button>
                              <button
                                type="button"
                                onClick={() => void deleteSource(src)}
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
                storageMode={storageStats?.mode ?? 'local'}
                selectedKey={
                  sampleTarget?.kind === 'workspace_table'
                    ? `${sampleTarget.schema}.${sampleTarget.table}`
                    : null
                }
                onRefresh={() => void refreshWorkspaceTables()}
                onSample={(tbl) => void loadWorkspaceTableSample(tbl, 0)}
                onSummarize={(tbl) => void summarizeWorkspaceTable(tbl)}
                onInsertSelect={insertWorkspaceTableSelect}
                onDrop={(tbl) => void dropWorkspaceTable(tbl)}
              />

              {/* Section 2: Workspace Saved Assets (Queries, Results, Visualizations, Notebooks) */}
              <div className="p-3 space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-indigo-600 dark:text-indigo-400">
                    Workspace Assets ({savedQueries.length + visualizations.length + notebooks.length})
                  </span>
                  <button
                    type="button"
                    onClick={() => openNotebook(null)}
                    className="inline-flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-500/10 hover:bg-indigo-500/20 px-2 py-0.5 text-[10px] font-semibold text-indigo-700 dark:text-indigo-300 cursor-pointer"
                  >
                    <Plus className="h-3 w-3" />
                    Notebook
                  </button>
                </div>

                {savedQueries.length === 0 && visualizations.length === 0 && notebooks.length === 0 ? (
                  <p className="text-[11px] text-slate-500 dark:text-slate-400">
                    Save queries, visualizations, or Jupyter notebooks in{' '}
                    <span className="font-semibold text-slate-700 dark:text-slate-200">
                      {activeWorkspace.name}
                    </span>
                    .
                  </p>
                ) : (
                  <div className="space-y-1.5">
                    {notebooks.map((nb) => (
                      <div
                        key={`nb-${nb.id}`}
                        className={`group flex items-center justify-between rounded-lg border px-2 py-1.5 transition ${
                          activeTab === 'notebooks' && activeNotebook?.id === nb.id
                            ? 'border-cyan-500/40 bg-cyan-500/10'
                            : 'border-transparent hover:border-cyan-500/30 hover:bg-cyan-500/10'
                        }`}
                      >
                        <button
                          type="button"
                          onClick={() => openNotebook(nb)}
                          className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
                        >
                          <BookOpen className="h-3.5 w-3.5 shrink-0 text-cyan-400" />
                          <div className="min-w-0">
                            <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                              {nb.name}
                            </p>
                            <p className="truncate font-mono text-[10px] text-slate-400">
                              Jupyter Notebook (.ipynb)
                            </p>
                          </div>
                        </button>
                        <button
                          type="button"
                          onClick={() => void deleteNotebook(nb.id)}
                          className="rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
                        >
                          <Trash2 className="h-3 w-3" />
                        </button>
                      </div>
                    ))}
                    {savedQueries.map((sq) => (
                      <div
                        key={`sq-${sq.id}`}
                        className="group flex items-center justify-between rounded-lg border border-transparent hover:border-indigo-500/30 hover:bg-indigo-500/10 px-2 py-1.5 transition"
                      >
                        <button
                          type="button"
                          onClick={() => openSavedQuery(sq)}
                          className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
                        >
                          <Bookmark className="h-3.5 w-3.5 shrink-0 text-indigo-400" />
                          <div className="min-w-0">
                            <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                              {sq.name}
                            </p>
                            <p className="truncate font-mono text-[10px] text-slate-400">
                              {sq.result_snapshot_json ? 'Query + Result' : 'Query'}
                            </p>
                          </div>
                        </button>
                        <button
                          type="button"
                          onClick={() => void deleteSavedQuery(sq.id)}
                          className="rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
                        >
                          <Trash2 className="h-3 w-3" />
                        </button>
                      </div>
                    ))}

                    {visualizations.map((v) => (
                      <div
                        key={`viz-${v.id}`}
                        className="group flex items-center justify-between rounded-lg border border-transparent hover:border-amber-500/30 hover:bg-amber-500/10 px-2 py-1.5 transition"
                      >
                        <button
                          type="button"
                          onClick={() => openSavedVisualization(v)}
                          className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
                        >
                          <LineChart className="h-3.5 w-3.5 shrink-0 text-amber-400" />
                          <div className="min-w-0">
                            <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                              {v.name}
                            </p>
                            <p className="truncate font-mono text-[10px] text-slate-400">
                              {v.chart_type.toUpperCase()} · {v.x_column} / {v.y_column}
                            </p>
                          </div>
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Section 3: Databricks Unity Catalog Explorer */}
              <div className="p-3">
                <div className="flex items-center justify-between mb-2.5">
                  <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-orange-600 dark:text-orange-400/90">
                    Unity Catalog ({ucConnections.length})
                  </span>
                  <button
                    type="button"
                    onClick={() => setShowUCModal(true)}
                    className="inline-flex items-center gap-1 rounded-lg border border-orange-500/30 bg-orange-500/10 hover:bg-orange-500/20 px-2 py-1 text-[11px] font-semibold text-orange-700 dark:text-orange-300 transition cursor-pointer"
                  >
                    <Plus className="h-3 w-3" />
                    Attach
                  </button>
                </div>

                {ucConnections.length === 0 ? (
                  <div className="rounded-xl border border-dashed border-orange-500/25 bg-orange-500/[0.04] p-3 text-center">
                    <p className="text-[11px] text-slate-500 dark:text-slate-400">
                      Attach Databricks UC to browse Delta tables and run <code className="text-orange-400">SUMMARIZE</code>.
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
                              onClick={() => toggleUCConnection(conn)}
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
                              onClick={() => void fetchUCTables(conn)}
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
                                            onClick={() => void loadUCSample(conn, schemaName, tbl.name, 0)}
                                            className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] text-slate-600 dark:text-slate-300 hover:border-cyan-400 cursor-pointer"
                                          >
                                            Sample
                                          </button>
                                          <button
                                            type="button"
                                            onClick={() => void summarizeUCTable(conn, schemaName, tbl.name)}
                                            className="rounded border border-slate-200 dark:border-white/10 px-1.5 py-0.5 text-[9px] text-slate-600 dark:text-slate-300 hover:border-amber-400 cursor-pointer"
                                          >
                                            Summarize
                                          </button>
                                          <button
                                            type="button"
                                            onClick={() =>
                                              setSql(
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

            {/* Workspace Storage Meter & Maintenance Controls */}
            {storageStats && (
              <div className="border-t border-slate-200/80 dark:border-white/[0.08] px-3 py-2.5 shrink-0 space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <HardDrive className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400 shrink-0" />
                    <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400 truncate">
                      Workspace Storage
                    </span>
                  </div>
                  <span
                    className={`rounded px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase ${
                      storageStats.mode === 'ducklake'
                        ? 'bg-indigo-500/15 text-indigo-600 dark:text-indigo-300'
                        : storageStats.mode === 'memory'
                          ? 'bg-slate-500/15 text-slate-600 dark:text-slate-300'
                          : 'bg-cyan-500/15 text-cyan-700 dark:text-cyan-300'
                    }`}
                  >
                    {storageStats.mode}
                  </span>
                </div>

                {storageStats.mode === 'local' ? (
                  <>
                    {(() => {
                      const pct =
                        storageStats.quota_bytes > 0
                          ? Math.min(100, Math.round((storageStats.used_bytes / storageStats.quota_bytes) * 100))
                          : 0;
                      const barColor =
                        pct >= 85
                          ? 'bg-rose-500'
                          : pct >= 65
                            ? 'bg-amber-400'
                            : 'bg-cyan-400';
                      return (
                        <div className="space-y-1">
                          <div className="flex items-center justify-between font-mono text-[10px] text-slate-600 dark:text-slate-300">
                            <span>{formatStorageBytes(storageStats.used_bytes)}</span>
                            <span className="text-slate-400">
                              {storageStats.quota_bytes > 0
                                ? `/ ${formatStorageBytes(storageStats.quota_bytes)} (${pct}%)`
                                : 'No quota'}
                            </span>
                          </div>
                          {storageStats.quota_bytes > 0 && (
                            <div className="h-1.5 w-full rounded-full bg-slate-200 dark:bg-white/10 overflow-hidden">
                              <div
                                className={`h-full rounded-full transition-all ${barColor}`}
                                style={{ width: `${Math.max(pct, storageStats.used_bytes > 0 ? 3 : 0)}%` }}
                              />
                            </div>
                          )}
                          {storageStats.free_disk_bytes > 0 && (
                            <p className="font-mono text-[9px] text-slate-400">
                              Volume free: {formatStorageBytes(storageStats.free_disk_bytes)}
                            </p>
                          )}
                        </div>
                      );
                    })()}

                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        disabled={compactingStorage || resettingStorage}
                        onClick={() => void compactWorkspaceStorage()}
                        title="Run CHECKPOINT & VACUUM to reclaim unused space"
                        className="flex-1 inline-flex items-center justify-center gap-1 rounded-lg border border-slate-200 dark:border-white/10 bg-white/80 dark:bg-black/30 px-2 py-1 text-[10px] font-medium text-slate-700 dark:text-slate-300 hover:border-cyan-400 hover:text-cyan-600 dark:hover:text-cyan-300 disabled:opacity-50 cursor-pointer"
                      >
                        {compactingStorage ? (
                          <Loader2 className="h-3 w-3 animate-spin" />
                        ) : (
                          <RefreshCw className="h-3 w-3" />
                        )}
                        Compact
                      </button>
                      <button
                        type="button"
                        disabled={compactingStorage || resettingStorage}
                        onClick={() => void resetWorkspaceStorage()}
                        title="Remove persistent workspace .duckdb file"
                        className="flex-1 inline-flex items-center justify-center gap-1 rounded-lg border border-rose-500/25 bg-rose-500/5 px-2 py-1 text-[10px] font-medium text-rose-600 dark:text-rose-400 hover:bg-rose-500/15 disabled:opacity-50 cursor-pointer"
                      >
                        {resettingStorage ? (
                          <Loader2 className="h-3 w-3 animate-spin" />
                        ) : (
                          <RotateCcw className="h-3 w-3" />
                        )}
                        Reset DB
                      </button>
                    </div>
                  </>
                ) : storageStats.mode === 'ducklake' ? (
                  <div className="space-y-0.5">
                    <p
                      className="truncate font-mono text-[10px] text-slate-600 dark:text-slate-300"
                      title={storageStats.location}
                    >
                      {storageStats.location}
                    </p>
                    <p className="font-mono text-[9px] text-slate-400">
                      Parquet in object storage · spill-only container
                    </p>
                  </div>
                ) : (
                  <p className="font-mono text-[10px] text-slate-400">
                    In-memory only · ephemeral session storage
                  </p>
                )}

                {storageNotice && (
                  <p className="font-mono text-[10px] text-emerald-600 dark:text-emerald-400">
                    {storageNotice}
                  </p>
                )}
                {cloud?.storage_banner && (
                  <p className="rounded-lg border border-indigo-500/20 bg-indigo-500/5 px-2 py-1 font-mono text-[10px] text-indigo-700 dark:text-indigo-300">
                    {cloud.storage_banner}
                  </p>
                )}
              </div>
            )}

            {/* Recent Query Log */}
            <div className="border-t border-slate-200/80 dark:border-white/[0.08] h-36 flex flex-col shrink-0">
              <div className="flex items-center gap-1.5 px-3.5 py-2 border-b border-slate-200/70 dark:border-white/[0.06]">
                <History className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
                <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
                  Query Log
                </span>
              </div>
              <div className="flex-1 overflow-auto p-1.5 space-y-1">
                {history.length === 0 ? (
                  <p className="px-2 py-4 text-center text-[11px] text-slate-400">
                    No executions in this workspace.
                  </p>
                ) : (
                  history.map((item) => (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => setSql(item.sql)}
                      className="w-full rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 dark:hover:bg-white/[0.05] transition cursor-pointer"
                    >
                      <div className="flex items-center gap-1.5">
                        <span
                          className={`h-1.5 w-1.5 rounded-full shrink-0 ${
                            item.status === 'ok'
                              ? 'bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.8)]'
                              : 'bg-rose-500 shadow-[0_0_6px_rgba(244,63,94,0.8)]'
                          }`}
                        />
                        <span className="truncate font-mono text-[11px] text-slate-800 dark:text-slate-200">
                          {item.sql.replace(/\s+/g, ' ')}
                        </span>
                      </div>
                      <div className="mt-0.5 pl-3 font-mono text-[10px] text-slate-400">
                        {item.status === 'ok'
                          ? `${item.row_count} rows · ${item.duration_ms}ms`
                          : 'Execution Error'}
                      </div>
                    </button>
                  ))
                )}
              </div>
            </div>
          </aside>

          {/* Right Main Telemetry Workspace */}
          <main className="flex flex-1 flex-col gap-3 min-w-0 min-h-0">
            {/* SQL Command Console (hidden while authoring full-height Notebook or viewing Dashboard) */}
            {activeTab !== 'notebooks' && activeTab !== 'dashboard' && (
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
                    onClick={() => void summarizeCurrentSQL()}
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
                    onClick={() => setSql(formatDuckSQL(sql))}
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

              <SqlParamsBar
                sql={sql}
                params={activeParams}
                onChange={(next) => setActiveParams(next)}
              />

              <div className="flex-1 min-h-[120px] overflow-hidden rounded-b-2xl">
                <Suspense
                  fallback={
                    <div className="flex h-full items-center justify-center font-mono text-xs text-slate-400">
                      Loading SQL editor...
                    </div>
                  }
                >
                  <SqlEditor
                    key={`${activeWorkspace.id}:${activeSqlTabId}`}
                    value={sql}
                    onChange={setSql}
                    onRun={(q) => void runSQL(q)}
                    onSelectionChange={setSelectedSQL}
                    schema={schemaMap}
                    dark={dark}
                  />
                </Suspense>
              </div>
            </section>
            )}

            {/* Error Telemetry Banner */}
            {errorMsg && (
              <div className="shrink-0 rounded-xl border border-rose-500/40 bg-rose-500/15 backdrop-blur-md px-4 py-2.5 font-mono text-xs text-rose-700 dark:text-rose-200 shadow-lg">
                {errorMsg}
              </div>
            )}

            {/* Output Telemetry Deck */}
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
                    {queryResult?.source_warnings && queryResult.source_warnings.length > 0 && (
                      <div className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200">
                        <div className="flex items-start gap-2">
                          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
                          <div className="min-w-0 space-y-0.5">
                            <p className="font-semibold">
                              {queryResult.source_warnings.length === 1
                                ? '1 workspace source could not be loaded for this session:'
                                : `${queryResult.source_warnings.length} workspace sources could not be loaded for this session:`}
                            </p>
                            <ul className="space-y-0.5 font-mono text-[11px]">
                              {queryResult.source_warnings.map((w, idx) => (
                                <li key={`${w.name}-${idx}`} className="truncate" title={`${w.name}: ${w.error}`}>
                                  <span className="font-semibold">{w.name}</span>: {w.error}
                                </li>
                              ))}
                            </ul>
                          </div>
                        </div>
                      </div>
                    )}
                    <div className="flex-1 min-h-0">
                      <DataGrid
                        columns={queryResult?.columns ?? []}
                        rows={queryResult?.rows ?? []}
                        emptyMessage="Run a SQL query (⌘/Ctrl + Enter) to see results here."
                      />
                    </div>
                  </div>
                )}

                {activeTab === 'profile' && (
                  <QueryProfilerView
                    profile={queryResult?.profile ?? null}
                    loading={runningSQL}
                    canRunProfile={!!sql.trim()}
                    onRunProfile={() =>
                      void runSQL(selectedSQL || sql, { forceProfile: true, focusProfile: true })
                    }
                  />
                )}

                {activeTab === 'sample' && (
                  <div className="flex h-full flex-col">
                    {sampleResult?.source_warnings && sampleResult.source_warnings.length > 0 && (
                      <div className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200">
                        <div className="flex items-start gap-2">
                          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
                          <div className="min-w-0 space-y-0.5">
                            <p className="font-semibold">
                              {sampleResult.source_warnings.length === 1
                                ? '1 workspace source could not be loaded for this session:'
                                : `${sampleResult.source_warnings.length} workspace sources could not be loaded for this session:`}
                            </p>
                            <ul className="space-y-0.5 font-mono text-[11px]">
                              {sampleResult.source_warnings.map((w, idx) => (
                                <li key={`${w.name}-${idx}`} className="truncate" title={`${w.name}: ${w.error}`}>
                                  <span className="font-semibold">{w.name}</span>: {w.error}
                                </li>
                              ))}
                            </ul>
                          </div>
                        </div>
                      </div>
                    )}
                    <div className="flex-1 min-h-0">
                      <DataGrid
                        columns={sampleResult?.columns ?? []}
                        rows={sampleResult?.rows ?? []}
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
                    onRerun={rerunSummary}
                  />
                )}

                {activeTab === 'visualizations' && (
                  <ChartView
                    workspaceId={activeWorkspace.id}
                    sql={sql}
                    sqlParams={activeParams}
                    queryResult={queryResult}
                    savedVisualizations={visualizations}
                    activeSavedViz={activeSavedViz}
                    onSaved={(v) => {
                      setVisualizations((prev) => [v, ...prev]);
                      setActiveSavedViz(v);
                    }}
                    onDeleted={(id) => {
                      setVisualizations((prev) => prev.filter((v) => v.id !== id));
                      if (activeSavedViz?.id === id) setActiveSavedViz(null);
                    }}
                    onSelectSaved={openSavedVisualization}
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
                      onSaved={(nb, isNew) => {
                        setActiveNotebook(nb);
                        if (isNew) {
                          setNotebooks((prev) => [nb, ...prev]);
                        } else {
                          setNotebooks((prev) => prev.map((n) => (n.id === nb.id ? nb : n)));
                        }
                      }}
                      onNew={() => setActiveNotebook(null)}
                    />
                  </Suspense>
                )}

                {activeTab === 'dashboard' && (
                  <DashboardView
                    workspace={activeWorkspace}
                    counts={{
                      sources: sources.length,
                      savedQueries: savedQueries.length,
                      visualizations: visualizations.length,
                      notebooks: notebooks.length,
                    }}
                    visualizations={visualizations}
                    onRefreshed={(updated) => setVisualizations(updated)}
                    onOpenVisualization={openSavedVisualization}
                  />
                )}
              </div>
            </section>
          </main>
        </div>
      </div>

      <AddSourceModal
        open={showAddSource}
        onClose={() => setShowAddSource(false)}
        onCreated={handleDatasetsLoaded}
        s3Profiles={s3Profiles}
        workspaceId={activeWorkspace.id}
        demoPath={demoPath}
      />

      <S3ProfilesModal
        open={showS3Modal}
        onClose={() => setShowS3Modal(false)}
        profiles={s3Profiles}
        onCreated={(p) => setS3Profiles((prev) => [...prev, p])}
        onDeleted={(id) => setS3Profiles((prev) => prev.filter((p) => p.id !== id))}
      />

      <UCConnectionsModal
        open={showUCModal}
        onClose={() => setShowUCModal(false)}
        connections={ucConnections}
        onCreated={(c) => {
          setUCConnections((prev) => [...prev, c]);
          void fetchUCTables(c);
        }}
        onDeleted={(id) => setUCConnections((prev) => prev.filter((c) => c.id !== id))}
      />

      <WorkspacesModal
        open={showWorkspacesModal}
        onClose={() => setShowWorkspacesModal(false)}
        workspaces={workspaces}
        activeWorkspace={activeWorkspace}
        onSelect={switchWorkspace}
        onCreated={(ws) => {
          setWorkspaces((prev) => [...prev, ws]);
          switchWorkspace(ws);
        }}
        onDeleted={(id) => {
          const remaining = workspaces.filter((w) => w.id !== id);
          setWorkspaces(remaining);
          if (activeWorkspace.id === id && remaining[0]) {
            switchWorkspace(remaining[0]);
          }
        }}
      />
    </>
  );
}
