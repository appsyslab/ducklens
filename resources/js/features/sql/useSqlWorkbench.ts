import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  createDefaultSqlTab,
  loadWorkspaceSqlTabs,
  saveWorkspaceSqlTabs,
} from '../../components/SqlTabBar';
import { apiFetch, getXsrfToken } from '../../lib/csrf';
import { formatDuckSQL } from '../../lib/formatSql';
import { isDdlStatement, parseStoredParams, syncParamsWithSql } from '../../lib/sqlParams';
import {
  INSTANT_RUN_DEBOUNCE_MS,
  INSTANT_RUN_MAX_PREVIEW_ROWS,
  clampQueryForInstantRun,
  isSafeInstantRunQuery,
} from './instantRun';
import type {
  QueryHistoryItem,
  QueryParam,
  QueryResult,
  SavedQuery,
  SourceWarning,
  SqlTab,
} from '../../types';

export interface RunSqlOptions {
  forceProfile?: boolean;
  focusProfile?: boolean;
}

export interface UseSqlWorkbenchOptions {
  workspaceId: number;
  initialSavedQueries: SavedQuery[];
  initialHistory: QueryHistoryItem[];
  getActiveQueryResult?: (tabId: string) => QueryResult | null;
  onQueryResult?: (tabId: string, result: QueryResult | null) => void;
  onTabClosed?: (tabId: string) => void;
  onSourceWarnings?: (warnings?: SourceWarning[]) => void;
  onError?: (msg: string | null) => void;
  onBeforeRun?: (options: { focusProfile?: boolean; shouldProfile: boolean }) => void;
  onOpenSavedQueryResult?: (tabId: string, result: QueryResult | null) => void;
  onDdlExecuted?: () => void;
  onQuerySucceeded?: () => void;
}

export function useSqlWorkbench({
  workspaceId,
  initialSavedQueries,
  initialHistory,
  getActiveQueryResult,
  onQueryResult,
  onTabClosed,
  onSourceWarnings,
  onError,
  onBeforeRun,
  onOpenSavedQueryResult,
  onDdlExecuted,
  onQuerySucceeded,
}: UseSqlWorkbenchOptions) {
  const initialTabState = useRef<{ tabs: SqlTab[]; activeTabId: string } | null>(null);
  if (initialTabState.current === null) {
    initialTabState.current = loadWorkspaceSqlTabs(workspaceId);
  }

  const [sqlTabs, setSqlTabs] = useState<SqlTab[]>(initialTabState.current.tabs);
  const [activeSqlTabId, setActiveSqlTabId] = useState<string>(
    initialTabState.current.activeTabId,
  );
  const [tabParams, setTabParams] = useState<Record<string, QueryParam[]>>({});
  const [selectedSQL, setSelectedSQL] = useState('');
  const [activeQueryID, setActiveQueryID] = useState<string | null>(null);
  const [profileEnabled, setProfileEnabled] = useState(false);
  const [instantRunEnabled, setInstantRunEnabled] = useState(false);
  const [maxRows, setMaxRows] = useState<number>(1000);
  const [runningSQL, setRunningSQL] = useState(false);

  const [savedQueries, setSavedQueries] = useState<SavedQuery[]>(initialSavedQueries ?? []);
  const [history, setHistory] = useState<QueryHistoryItem[]>(initialHistory ?? []);

  const [showSaveQueryForm, setShowSaveQueryForm] = useState(false);
  const [saveQueryName, setSaveQueryName] = useState('');
  const [savingQuery, setSavingQuery] = useState(false);

  const hydratedWorkspaceRef = useRef<number>(workspaceId);

  // Refs for stable callbacks
  const activeSqlTabIdRef = useRef(activeSqlTabId);
  activeSqlTabIdRef.current = activeSqlTabId;

  const sqlTabsRef = useRef(sqlTabs);
  sqlTabsRef.current = sqlTabs;

  const activeSqlTab = useMemo(
    () => sqlTabs.find((t) => t.id === activeSqlTabId) ?? sqlTabs[0],
    [sqlTabs, activeSqlTabId],
  );
  const sql = activeSqlTab?.sql ?? '';
  const activeParams = useMemo(
    () => syncParamsWithSql(sql, tabParams[activeSqlTabId] ?? []),
    [sql, tabParams, activeSqlTabId],
  );

  const sqlRef = useRef(sql);
  sqlRef.current = sql;
  const activeParamsRef = useRef(activeParams);
  activeParamsRef.current = activeParams;
  const profileEnabledRef = useRef(profileEnabled);
  profileEnabledRef.current = profileEnabled;
  const maxRowsRef = useRef(maxRows);
  maxRowsRef.current = maxRows;
  const runningSQLRef = useRef(runningSQL);
  runningSQLRef.current = runningSQL;
  const lastInstantRunSqlRef = useRef<string>('');
  const activeQueryIDRef = useRef(activeQueryID);
  activeQueryIDRef.current = activeQueryID;
  const saveQueryNameRef = useRef(saveQueryName);
  saveQueryNameRef.current = saveQueryName;

  const callbacksRef = useRef({
    getActiveQueryResult,
    onQueryResult,
    onTabClosed,
    onSourceWarnings,
    onError,
    onBeforeRun,
    onOpenSavedQueryResult,
    onDdlExecuted,
    onQuerySucceeded,
  });
  callbacksRef.current = {
    getActiveQueryResult,
    onQueryResult,
    onTabClosed,
    onSourceWarnings,
    onError,
    onBeforeRun,
    onOpenSavedQueryResult,
    onDdlExecuted,
    onQuerySucceeded,
  };

  // Sync local state when switching workspaces
  const initialDataRef = useRef({ initialSavedQueries, initialHistory });
  initialDataRef.current = { initialSavedQueries, initialHistory };
  const isFirstWorkspaceMount = useRef(true);
  useEffect(() => {
    if (isFirstWorkspaceMount.current) {
      isFirstWorkspaceMount.current = false;
      return;
    }
    setSavedQueries(initialDataRef.current.initialSavedQueries ?? []);
    setHistory(initialDataRef.current.initialHistory ?? []);
    const loaded = loadWorkspaceSqlTabs(workspaceId);
    hydratedWorkspaceRef.current = workspaceId;
    setSqlTabs(loaded.tabs);
    setActiveSqlTabId(loaded.activeTabId);
    setTabParams({});
    setSelectedSQL('');
    setShowSaveQueryForm(false);
    setSaveQueryName('');
  }, [workspaceId]);

  // Debounced autosave of SQL tabs for the active workspace
  useEffect(() => {
    if (hydratedWorkspaceRef.current !== workspaceId) return;
    const timer = window.setTimeout(() => {
      saveWorkspaceSqlTabs(workspaceId, sqlTabs, activeSqlTabId);
    }, 250);
    return () => window.clearTimeout(timer);
  }, [workspaceId, sqlTabs, activeSqlTabId]);

  const setSql = useCallback((nextSql: string) => {
    const targetId = activeSqlTabIdRef.current;
    setSqlTabs((prev) =>
      prev.map((tab) =>
        tab.id === targetId ? { ...tab, sql: nextSql, updatedAt: Date.now() } : tab,
      ),
    );
  }, []);

  const setActiveParams = useCallback((next: QueryParam[], targetTabId?: string) => {
    const tabId = targetTabId ?? activeSqlTabIdRef.current;
    setTabParams((prev) => ({ ...prev, [tabId]: next }));
  }, []);

  const createSqlTab = useCallback(() => {
    const nextNum = sqlTabsRef.current.length + 1;
    const nextTab = createDefaultSqlTab(nextNum);
    setSqlTabs((prev) => [...prev, nextTab]);
    setActiveSqlTabId(nextTab.id);
    setSelectedSQL('');
  }, []);

  const selectSqlTab = useCallback((tabId: string) => {
    setActiveSqlTabId(tabId);
    setSelectedSQL('');
  }, []);

  const renameSqlTab = useCallback((tabId: string, title: string) => {
    setSqlTabs((prev) =>
      prev.map((tab) => (tab.id === tabId ? { ...tab, title, updatedAt: Date.now() } : tab)),
    );
  }, []);

  const closeSqlTab = useCallback((tabId: string) => {
    const currentTabs = sqlTabsRef.current;
    if (currentTabs.length <= 1) return;
    const idx = currentTabs.findIndex((t) => t.id === tabId);
    const remaining = currentTabs.filter((t) => t.id !== tabId);
    setSqlTabs(remaining);
    callbacksRef.current.onTabClosed?.(tabId);
    if (activeSqlTabIdRef.current === tabId) {
      const fallback = remaining[Math.max(0, idx - 1)] ?? remaining[0];
      setActiveSqlTabId(fallback.id);
      setSelectedSQL('');
    }
  }, []);

  const formatCurrentSql = useCallback(() => {
    setSql(formatDuckSQL(sqlRef.current));
  }, [setSql]);

  const runSQL = useCallback(
    async (sqlToRun?: string, options?: RunSqlOptions) => {
      const effectiveSql = sqlToRun ?? sqlRef.current;
      if (!effectiveSql.trim()) return;

      const targetTabId = activeSqlTabIdRef.current;
      const shouldProfile = options?.forceProfile ?? profileEnabledRef.current;
      const qid = `q_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;

      setActiveQueryID(qid);
      setRunningSQL(true);
      callbacksRef.current.onError?.(null);
      callbacksRef.current.onBeforeRun?.({
        focusProfile: options?.focusProfile,
        shouldProfile,
      });

      const res = await apiFetch<{
        result?: QueryResult;
        history?: QueryHistoryItem;
        error?: string;
      }>('/queries/execute', {
        method: 'POST',
        body: JSON.stringify({
          workspace_id: workspaceId,
          query_id: qid,
          sql: effectiveSql,
          params: activeParamsRef.current,
          max_rows: maxRowsRef.current,
          profile: shouldProfile,
        }),
      });

      setRunningSQL(false);
      setActiveQueryID(null);

      if (res.data.history) {
        setHistory((prev) => [res.data.history!, ...prev].slice(0, 25));
      }

      if (!res.ok || !res.data.result) {
        callbacksRef.current.onError?.(res.data.error ?? 'Query failed.');
        return;
      }

      callbacksRef.current.onQueryResult?.(targetTabId, res.data.result);
      callbacksRef.current.onSourceWarnings?.(res.data.result.source_warnings);
      callbacksRef.current.onQuerySucceeded?.();
      if (isDdlStatement(effectiveSql)) {
        callbacksRef.current.onDdlExecuted?.();
      }
    },
    [workspaceId],
  );

  const cancelActiveQuery = useCallback(async () => {
    const qid = activeQueryIDRef.current;
    if (!qid) return;
    await apiFetch('/queries/cancel', {
      method: 'POST',
      body: JSON.stringify({ query_id: qid }),
    });
  }, []);

  const exportQuery = useCallback(
    async (format: 'csv' | 'json' | 'parquet') => {
      const currentSql = sqlRef.current;
      if (!currentSql.trim()) return;
      callbacksRef.current.onError?.(null);

      const res = await fetch('/queries/export', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-XSRF-TOKEN': getXsrfToken(),
        },
        credentials: 'same-origin',
        body: JSON.stringify({
          workspace_id: workspaceId,
          sql: currentSql,
          params: activeParamsRef.current,
          format,
        }),
      });

      if (!res.ok) {
        const errData = (await res.json().catch(() => ({}))) as { error?: string };
        callbacksRef.current.onError?.(errData.error ?? 'Export failed.');
        return;
      }

      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `duckdb-export.${format}`;
      a.click();
      URL.revokeObjectURL(url);
    },
    [workspaceId],
  );

  const saveCurrentQuery = useCallback(async () => {
    const name = saveQueryNameRef.current.trim();
    const currentSql = sqlRef.current;
    if (!name || !currentSql.trim()) return;
    setSavingQuery(true);
    callbacksRef.current.onError?.(null);

    const currentResult =
      callbacksRef.current.getActiveQueryResult?.(activeSqlTabIdRef.current) ?? null;
    const snapshot = currentResult
      ? JSON.stringify({
          ...currentResult,
          rows: currentResult.rows.slice(0, 100),
        })
      : '';

    const res = await apiFetch<SavedQuery & { message?: string }>(
      `/workspaces/${workspaceId}/saved-queries`,
      {
        method: 'POST',
        body: JSON.stringify({
          name,
          sql: currentSql,
          params_json: JSON.stringify(activeParamsRef.current),
          result_snapshot_json: snapshot,
        }),
      },
    );

    setSavingQuery(false);
    if (!res.ok) {
      callbacksRef.current.onError?.(res.data.message ?? 'Failed to save query to workspace.');
      return;
    }

    setSavedQueries((prev) => [res.data, ...prev]);
    setSaveQueryName('');
    setShowSaveQueryForm(false);
  }, [workspaceId]);

  const openSavedQuery = useCallback(
    (sq: SavedQuery) => {
      const targetTabId = activeSqlTabIdRef.current;
      setSql(sq.sql);
      setActiveParams(syncParamsWithSql(sq.sql, parseStoredParams(sq.params_json)), targetTabId);
      callbacksRef.current.onError?.(null);
      if (sq.result_snapshot_json) {
        try {
          const parsed = JSON.parse(sq.result_snapshot_json) as QueryResult;
          callbacksRef.current.onOpenSavedQueryResult?.(targetTabId, parsed);
          return;
        } catch {
          // ignore invalid snapshot
        }
      }
      callbacksRef.current.onOpenSavedQueryResult?.(targetTabId, null);
    },
    [setSql, setActiveParams],
  );

  const deleteSavedQuery = useCallback(async (id: number) => {
    const res = await apiFetch(`/saved-queries/${id}`, { method: 'DELETE' });
    if (res.ok) {
      setSavedQueries((prev) => prev.filter((q) => q.id !== id));
    }
  }, []);

  const getSqlAndParams = useCallback(
    () => ({ sql: sqlRef.current, params: activeParamsRef.current }),
    [],
  );

  // Optional debounced Instant Run for safe single read-only SELECT/WITH queries.
  useEffect(() => {
    if (!instantRunEnabled) {
      lastInstantRunSqlRef.current = '';
      return;
    }
    const raw = sql.trim();
    if (!raw || !isSafeInstantRunQuery(raw)) return;
    const clamped = clampQueryForInstantRun(raw, Math.min(maxRows, INSTANT_RUN_MAX_PREVIEW_ROWS));
    if (!clamped || clamped === lastInstantRunSqlRef.current) return;

    const timer = window.setTimeout(() => {
      if (runningSQLRef.current) return;
      lastInstantRunSqlRef.current = clamped;
      void runSQL(clamped);
    }, INSTANT_RUN_DEBOUNCE_MS);
    return () => window.clearTimeout(timer);
  }, [instantRunEnabled, sql, maxRows, runSQL]);

  return useMemo(
    () => ({
      sqlTabs,
      activeSqlTabId,
      activeSqlTab,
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
      activeQueryID,
      savedQueries,
      history,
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
      deleteSavedQuery,
      getSqlAndParams,
    }),
    [
      sqlTabs,
      activeSqlTabId,
      activeSqlTab,
      sql,
      activeParams,
      selectedSQL,
      profileEnabled,
      instantRunEnabled,
      maxRows,
      runningSQL,
      activeQueryID,
      savedQueries,
      history,
      showSaveQueryForm,
      saveQueryName,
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
      deleteSavedQuery,
      getSqlAndParams,
    ],
  );
}

export type SqlWorkbenchState = ReturnType<typeof useSqlWorkbench>;
