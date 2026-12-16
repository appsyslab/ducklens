import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type {
  AttachedDBTableInfo,
  DataSource,
  S3Profile,
  SourceWarning,
  UCConnection,
  UCTableInfo,
  WorkspaceTableInfo,
} from '../../types';
import { isSourceReadOnly } from './helpers';

export interface UseSourcesOptions {
  workspaceId: number;
  demoPath: string;
  initialSources: DataSource[];
  initialS3Profiles: S3Profile[];
  initialUCConnections: UCConnection[];
  onError?: (msg: string | null) => void;
  onDatasetsLoaded?: (newSources: DataSource[]) => void;
  onSourceDeleted?: (sourceId: number) => void;
  onWorkspaceTableDropped?: (schema: string, table: string) => void;
  onLocalStorageMutated?: () => void;
}

export function useSources({
  workspaceId,
  demoPath,
  initialSources,
  initialS3Profiles,
  initialUCConnections,
  onError,
  onDatasetsLoaded,
  onSourceDeleted,
  onWorkspaceTableDropped,
  onLocalStorageMutated,
}: UseSourcesOptions) {
  const [sources, setSources] = useState<DataSource[]>(initialSources ?? []);
  const [s3Profiles, setS3Profiles] = useState<S3Profile[]>(initialS3Profiles ?? []);
  const [ucConnections, setUCConnections] = useState<UCConnection[]>(initialUCConnections ?? []);

  const [workspaceTables, setWorkspaceTables] = useState<WorkspaceTableInfo[]>([]);
  const [loadingWorkspaceTables, setLoadingWorkspaceTables] = useState(false);

  const [expandedDBSources, setExpandedDBSources] = useState<Record<number, boolean>>({});
  const [dbTablesBySource, setDBTablesBySource] = useState<Record<number, AttachedDBTableInfo[]>>(
    {},
  );
  const [loadingDBTables, setLoadingDBTables] = useState<Record<number, boolean>>({});
  const [dbTablesError, setDBTablesError] = useState<Record<number, string>>({});
  const [sourceWarningsByName, setSourceWarningsByName] = useState<Record<string, string>>({});

  const [expandedUC, setExpandedUC] = useState<Record<number, boolean>>({});
  const [ucTables, setUCTables] = useState<Record<number, UCTableInfo[]>>({});
  const [loadingUC, setLoadingUC] = useState<Record<number, boolean>>({});

  const [schemaMap, setSchemaMap] = useState<Record<string, string[]>>({});

  const onErrorRef = useRef(onError);
  const onDatasetsLoadedRef = useRef(onDatasetsLoaded);
  const onSourceDeletedRef = useRef(onSourceDeleted);
  const onWorkspaceTableDroppedRef = useRef(onWorkspaceTableDropped);
  const onLocalStorageMutatedRef = useRef(onLocalStorageMutated);
  onErrorRef.current = onError;
  onDatasetsLoadedRef.current = onDatasetsLoaded;
  onSourceDeletedRef.current = onSourceDeleted;
  onWorkspaceTableDroppedRef.current = onWorkspaceTableDropped;
  onLocalStorageMutatedRef.current = onLocalStorageMutated;

  const expandedDBRef = useRef(expandedDBSources);
  const dbTablesRef = useRef(dbTablesBySource);
  const loadingDBRef = useRef(loadingDBTables);
  const expandedUCRef = useRef(expandedUC);
  const ucTablesRef = useRef(ucTables);
  expandedDBRef.current = expandedDBSources;
  dbTablesRef.current = dbTablesBySource;
  loadingDBRef.current = loadingDBTables;
  expandedUCRef.current = expandedUC;
  ucTablesRef.current = ucTables;

  const syncSourceWarnings = useCallback((warnings?: SourceWarning[]) => {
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
  }, []);

  const refreshWorkspaceTables = useCallback(
    async (wsId = workspaceId) => {
      setLoadingWorkspaceTables(true);
      const res = await apiFetch<{ tables?: WorkspaceTableInfo[]; error?: string }>(
        `/workspaces/${wsId}/tables`,
      );
      setLoadingWorkspaceTables(false);
      if (res.ok && res.data.tables) {
        setWorkspaceTables(res.data.tables);
      }
    },
    [workspaceId],
  );

  // Sync on workspace switch
  const initialSourcesRef = useRef(initialSources);
  initialSourcesRef.current = initialSources;
  const isFirstWorkspaceMount = useRef(true);
  useEffect(() => {
    if (!isFirstWorkspaceMount.current) {
      setSources(initialSourcesRef.current ?? []);
      setSourceWarningsByName({});
    } else {
      isFirstWorkspaceMount.current = false;
    }
    void refreshWorkspaceTables(workspaceId);
  }, [workspaceId, refreshWorkspaceTables]);

  // Fetch schema map for SQL editor autocomplete
  useEffect(() => {
    if (sources.length === 0 && workspaceTables.length === 0) {
      setSchemaMap({});
      return;
    }
    let cancelled = false;
    void apiFetch<{ tables?: Record<string, string[]> }>(
      `/schema?workspace_id=${workspaceId}`,
    ).then((res) => {
      if (!cancelled && res.ok && res.data.tables) {
        setSchemaMap(res.data.tables);
      }
    });
    return () => {
      cancelled = true;
    };
  }, [sources, workspaceId, workspaceTables]);

  const appendSources = useCallback((newSources: DataSource[]) => {
    setSources((prev) => [...prev, ...newSources]);
    onDatasetsLoadedRef.current?.(newSources);
  }, []);

  const deleteSource = useCallback(async (source: DataSource) => {
    const res = await apiFetch(`/sources/${source.id}`, { method: 'DELETE' });
    if (res.ok) {
      setSources((prev) => prev.filter((s) => s.id !== source.id));
      onSourceDeletedRef.current?.(source.id);
    }
  }, []);

  const loadDemoSource = useCallback(async () => {
    onErrorRef.current?.(null);
    const res = await apiFetch<DataSource & { message?: string }>('/sources', {
      method: 'POST',
      body: JSON.stringify({
        workspace_id: workspaceId,
        name: 'demo_sales',
        path: demoPath,
        source_type: 'local',
        format: 'csv',
      }),
    });
    if (res.ok) {
      appendSources([res.data]);
    } else {
      onErrorRef.current?.(res.data.message ?? 'Could not register demo dataset.');
    }
  }, [workspaceId, demoPath, appendSources]);

  const dropWorkspaceTable = useCallback(
    async (tbl: WorkspaceTableInfo) => {
      const label = tbl.schema === 'main' ? tbl.name : `${tbl.schema}.${tbl.name}`;
      const kind = tbl.type === 'VIEW' ? 'view' : 'table';
      if (
        !window.confirm(
          `Drop ${kind} "${label}" from this workspace? This action cannot be undone.`,
        )
      ) {
        return;
      }

      onErrorRef.current?.(null);
      const qs = new URLSearchParams({
        schema: tbl.schema,
        table: tbl.name,
        type: tbl.type,
      });
      const res = await apiFetch<{ dropped?: boolean; error?: string }>(
        `/workspaces/${workspaceId}/tables?${qs.toString()}`,
        { method: 'DELETE' },
      );

      if (!res.ok || res.data.error) {
        onErrorRef.current?.(res.data.error ?? `Could not drop ${label}.`);
        return;
      }

      onWorkspaceTableDroppedRef.current?.(tbl.schema, tbl.name);
      void refreshWorkspaceTables(workspaceId);
      onLocalStorageMutatedRef.current?.();
    },
    [workspaceId, refreshWorkspaceTables],
  );

  const refreshAttachedDBTables = useCallback(async (src: DataSource) => {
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
  }, []);

  const toggleAttachedDB = useCallback(
    async (src: DataSource) => {
      const nextOpen = !expandedDBRef.current[src.id];
      setExpandedDBSources((prev) => ({ ...prev, [src.id]: nextOpen }));
      if (nextOpen && !dbTablesRef.current[src.id] && !loadingDBRef.current[src.id]) {
        await refreshAttachedDBTables(src);
      }
    },
    [refreshAttachedDBTables],
  );

  const toggleAttachedDBReadOnly = useCallback(async (src: DataSource) => {
    const currentRO = isSourceReadOnly(src);
    onErrorRef.current?.(null);
    const res = await apiFetch<
      DataSource & { message?: string; errors?: Record<string, string | string[]> }
    >(`/sources/${src.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ read_only: !currentRO }),
    });
    if (!res.ok) {
      const firstErr = res.data.errors ? Object.values(res.data.errors)[0] : null;
      const msg = Array.isArray(firstErr)
        ? firstErr[0]
        : (firstErr ?? res.data.message ?? 'Could not update database access mode.');
      onErrorRef.current?.(msg);
      return;
    }
    setSources((prev) => prev.map((s) => (s.id === src.id ? res.data : s)));
  }, []);

  const fetchUCTables = useCallback(async (conn: UCConnection) => {
    setLoadingUC((prev) => ({ ...prev, [conn.id]: true }));
    onErrorRef.current?.(null);

    const res = await apiFetch<{ tables?: UCTableInfo[]; error?: string }>(
      `/uc-connections/${conn.id}/tables`,
    );

    setLoadingUC((prev) => ({ ...prev, [conn.id]: false }));

    if (!res.ok || res.data.error) {
      onErrorRef.current?.(
        res.data.error ?? `Failed to load tables for Unity Catalog "${conn.name}".`,
      );
      return;
    }

    setUCTables((prev) => ({ ...prev, [conn.id]: res.data.tables ?? [] }));
    setExpandedUC((prev) => ({ ...prev, [conn.id]: true }));
  }, []);

  const toggleUCConnection = useCallback(
    (conn: UCConnection) => {
      const isOpen = !!expandedUCRef.current[conn.id];
      if (isOpen) {
        setExpandedUC((prev) => ({ ...prev, [conn.id]: false }));
        return;
      }
      setExpandedUC((prev) => ({ ...prev, [conn.id]: true }));
      if (!ucTablesRef.current[conn.id]) {
        void fetchUCTables(conn);
      }
    },
    [fetchUCTables],
  );

  const addS3Profile = useCallback((p: S3Profile) => {
    setS3Profiles((prev) => [...prev, p]);
  }, []);

  const removeS3Profile = useCallback((id: number) => {
    setS3Profiles((prev) => prev.filter((p) => p.id !== id));
  }, []);

  const addUCConnection = useCallback(
    (c: UCConnection) => {
      setUCConnections((prev) => [...prev, c]);
      void fetchUCTables(c);
    },
    [fetchUCTables],
  );

  const removeUCConnection = useCallback((id: number) => {
    setUCConnections((prev) => prev.filter((c) => c.id !== id));
  }, []);

  return {
    sources,
    s3Profiles,
    ucConnections,
    workspaceTables,
    loadingWorkspaceTables,
    expandedDBSources,
    dbTablesBySource,
    loadingDBTables,
    dbTablesError,
    sourceWarningsByName,
    expandedUC,
    ucTables,
    loadingUC,
    schemaMap,
    syncSourceWarnings,
    refreshWorkspaceTables,
    appendSources,
    deleteSource,
    loadDemoSource,
    dropWorkspaceTable,
    refreshAttachedDBTables,
    toggleAttachedDB,
    toggleAttachedDBReadOnly,
    fetchUCTables,
    toggleUCConnection,
    addS3Profile,
    removeS3Profile,
    addUCConnection,
    removeUCConnection,
  };
}
