import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type {
  AttachedDBTableInfo,
  DataSource,
  QueryParam,
  QueryResult,
  SourceWarning,
  SummaryResult,
  UCConnection,
  WorkspaceTableInfo,
} from '../../types';
import { formatTargetLabel, type ActiveTarget, type OutputTab } from '../workbench/types';

export interface UseResultsStateOptions {
  workspaceId: number;
  onSourceWarnings?: (warnings?: SourceWarning[]) => void;
}

export function useResultsState({ workspaceId, onSourceWarnings }: UseResultsStateOptions) {
  const [activeTab, setActiveTab] = useState<OutputTab>('results');
  const [tabResults, setTabResults] = useState<Record<string, QueryResult | null>>({});

  const [sampleTarget, setSampleTarget] = useState<ActiveTarget | null>(null);
  const [sampleResult, setSampleResult] = useState<QueryResult | null>(null);
  const [sampleOffset, setSampleOffset] = useState(0);
  const [loadingSample, setLoadingSample] = useState(false);

  const [summaryTarget, setSummaryTarget] = useState<ActiveTarget>({ kind: 'sql' });
  const [summaryResult, setSummaryResult] = useState<SummaryResult | null>(null);
  const [samplePercent, setSamplePercent] = useState(100);
  const [loadingSummary, setLoadingSummary] = useState(false);

  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const onSourceWarningsRef = useRef(onSourceWarnings);
  onSourceWarningsRef.current = onSourceWarnings;

  const samplePercentRef = useRef(samplePercent);
  samplePercentRef.current = samplePercent;

  const sampleTargetRef = useRef(sampleTarget);
  sampleTargetRef.current = sampleTarget;

  const summaryTargetRef = useRef(summaryTarget);
  summaryTargetRef.current = summaryTarget;

  useEffect(() => {
    setTabResults({});
    setSampleResult(null);
    setSummaryResult(null);
    setSampleTarget(null);
    setErrorMsg(null);
  }, [workspaceId]);

  const setTabResult = useCallback((tabId: string, next: QueryResult | null) => {
    setTabResults((prev) => ({ ...prev, [tabId]: next }));
  }, []);

  const removeTabResult = useCallback((tabId: string) => {
    setTabResults((prev) => {
      if (!(tabId in prev)) return prev;
      const copy = { ...prev };
      delete copy[tabId];
      return copy;
    });
  }, []);

  const loadSample = useCallback(async (source: DataSource, offset = 0) => {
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
    onSourceWarningsRef.current?.(res.data.source_warnings);
  }, []);

  const loadUCSample = useCallback(
    async (conn: UCConnection, schema: string, table: string, offset = 0) => {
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
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [],
  );

  const loadWorkspaceTableSample = useCallback(
    async (tbl: WorkspaceTableInfo, offset = 0) => {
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
        `/workspaces/${workspaceId}/tables/sample?${qs.toString()}`,
      );

      setLoadingSample(false);
      if (!res.ok || res.data.error) {
        setErrorMsg(res.data.error ?? `Could not sample ${tbl.schema}.${tbl.name}.`);
        return;
      }
      setSampleResult(res.data);
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [workspaceId],
  );

  const loadAttachedDBTableSample = useCallback(
    async (src: DataSource, tbl: AttachedDBTableInfo, offset = 0) => {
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
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [],
  );

  const summarizeSource = useCallback(async (source: DataSource, pct?: number) => {
    const effectivePct = pct ?? samplePercentRef.current;
    setSummaryTarget({ kind: 'source', source });
    setLoadingSummary(true);
    setErrorMsg(null);
    setActiveTab('summarize');

    const res = await apiFetch<SummaryResult & { error?: string }>(
      `/sources/${source.id}/summarize`,
      {
        method: 'POST',
        body: JSON.stringify({ sample_percent: effectivePct }),
      },
    );

    setLoadingSummary(false);

    if (!res.ok || res.data.error) {
      setErrorMsg(res.data.error ?? `Failed to summarize "${source.name}".`);
      return;
    }

    setSummaryResult(res.data);
    onSourceWarningsRef.current?.(res.data.source_warnings);
  }, []);

  const summarizeUCTable = useCallback(
    async (conn: UCConnection, schema: string, table: string, pct?: number) => {
      const effectivePct = pct ?? samplePercentRef.current;
      setSummaryTarget({ kind: 'uc', conn, schema, table });
      setLoadingSummary(true);
      setErrorMsg(null);
      setActiveTab('summarize');

      const res = await apiFetch<SummaryResult & { error?: string }>(
        `/uc-connections/${conn.id}/summarize`,
        {
          method: 'POST',
          body: JSON.stringify({ schema, table, sample_percent: effectivePct }),
        },
      );

      setLoadingSummary(false);

      if (!res.ok || res.data.error) {
        setErrorMsg(res.data.error ?? `Failed to summarize ${conn.name}.${schema}.${table}.`);
        return;
      }

      setSummaryResult(res.data);
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [],
  );

  const summarizeWorkspaceTable = useCallback(
    async (tbl: WorkspaceTableInfo, pct?: number) => {
      const effectivePct = pct ?? samplePercentRef.current;
      setSummaryTarget({ kind: 'workspace_table', schema: tbl.schema, table: tbl.name });
      setLoadingSummary(true);
      setErrorMsg(null);
      setActiveTab('summarize');

      const res = await apiFetch<SummaryResult & { error?: string }>(
        `/workspaces/${workspaceId}/tables/summarize`,
        {
          method: 'POST',
          body: JSON.stringify({
            schema: tbl.schema,
            table: tbl.name,
            sample_percent: effectivePct,
          }),
        },
      );

      setLoadingSummary(false);
      if (!res.ok || res.data.error) {
        setErrorMsg(res.data.error ?? `Could not summarize ${tbl.schema}.${tbl.name}.`);
        return;
      }
      setSummaryResult(res.data);
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [workspaceId],
  );

  const summarizeAttachedDBTable = useCallback(
    async (src: DataSource, tbl: AttachedDBTableInfo, pct?: number) => {
      const effectivePct = pct ?? samplePercentRef.current;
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
            sample_percent: effectivePct,
          }),
        },
      );
      setLoadingSummary(false);
      if (!res.ok || res.data.error) {
        setErrorMsg(res.data.error ?? `Could not summarize ${src.name}.${tbl.name}.`);
        return;
      }
      setSummaryResult(res.data);
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [],
  );

  const summarizeCurrentSQL = useCallback(
    async (sql: string, params: QueryParam[], pct?: number) => {
      if (!sql.trim()) return;
      const effectivePct = pct ?? samplePercentRef.current;
      setSummaryTarget({ kind: 'sql' });
      setLoadingSummary(true);
      setErrorMsg(null);
      setActiveTab('summarize');

      const res = await apiFetch<SummaryResult & { error?: string }>('/queries/summarize', {
        method: 'POST',
        body: JSON.stringify({
          workspace_id: workspaceId,
          sql,
          params,
          sample_percent: effectivePct,
        }),
      });

      setLoadingSummary(false);

      if (!res.ok || res.data.error) {
        setErrorMsg(res.data.error ?? 'Failed to summarize SQL query.');
        return;
      }

      setSummaryResult(res.data);
      onSourceWarningsRef.current?.(res.data.source_warnings);
    },
    [workspaceId],
  );

  const rerunSummary = useCallback(
    (getSqlAndParams: () => { sql: string; params: QueryParam[] }) => {
      const target = summaryTargetRef.current;
      const pct = samplePercentRef.current;
      if (target.kind === 'source') {
        void summarizeSource(target.source, pct);
      } else if (target.kind === 'db_table') {
        void summarizeAttachedDBTable(
          target.source,
          { schema: target.schema, name: target.table, type: 'TABLE', columns: [] },
          pct,
        );
      } else if (target.kind === 'workspace_table') {
        void summarizeWorkspaceTable(
          { schema: target.schema, name: target.table, type: 'TABLE', columns: [] },
          pct,
        );
      } else if (target.kind === 'uc') {
        void summarizeUCTable(target.conn, target.schema, target.table, pct);
      } else {
        const { sql, params } = getSqlAndParams();
        void summarizeCurrentSQL(sql, params, pct);
      }
    },
    [
      summarizeSource,
      summarizeAttachedDBTable,
      summarizeWorkspaceTable,
      summarizeUCTable,
      summarizeCurrentSQL,
    ],
  );

  const pageSample = useCallback(
    (nextOffset: number) => {
      const target = sampleTargetRef.current;
      if (!target) return;
      if (target.kind === 'source') {
        void loadSample(target.source, nextOffset);
      } else if (target.kind === 'db_table') {
        void loadAttachedDBTableSample(
          target.source,
          { schema: target.schema, name: target.table, type: 'TABLE', columns: [] },
          nextOffset,
        );
      } else if (target.kind === 'workspace_table') {
        void loadWorkspaceTableSample(
          { schema: target.schema, name: target.table, type: 'TABLE', columns: [] },
          nextOffset,
        );
      } else if (target.kind === 'uc') {
        void loadUCSample(target.conn, target.schema, target.table, nextOffset);
      }
    },
    [loadSample, loadAttachedDBTableSample, loadWorkspaceTableSample, loadUCSample],
  );

  const clearSampleForSource = useCallback((sourceId: number) => {
    const target = sampleTargetRef.current;
    if (target?.kind === 'source' && target.source.id === sourceId) {
      setSampleTarget(null);
      setSampleResult(null);
    }
  }, []);

  const clearSampleForWorkspaceTable = useCallback((schema: string, table: string) => {
    const target = sampleTargetRef.current;
    if (
      target?.kind === 'workspace_table' &&
      target.schema === schema &&
      target.table === table
    ) {
      setSampleTarget(null);
      setSampleResult(null);
    }
  }, []);

  const clearForDatasetLoad = useCallback((activeTabId: string) => {
    setTabResults((prev) => ({ ...prev, [activeTabId]: null }));
    setSummaryResult(null);
    setErrorMsg(null);
  }, []);

  const sampleLabel = formatTargetLabel(sampleTarget);
  const summaryLabel = formatTargetLabel(summaryTarget, 'SQL Query');

  return useMemo(
    () => ({
      activeTab,
      setActiveTab,
      tabResults,
      setTabResult,
      removeTabResult,
      sampleTarget,
      sampleResult,
      sampleOffset,
      loadingSample,
      sampleLabel,
      summaryTarget,
      summaryResult,
      samplePercent,
      setSamplePercent,
      loadingSummary,
      summaryLabel,
      errorMsg,
      setErrorMsg,
      loadSample,
      loadUCSample,
      loadWorkspaceTableSample,
      loadAttachedDBTableSample,
      pageSample,
      summarizeSource,
      summarizeUCTable,
      summarizeWorkspaceTable,
      summarizeAttachedDBTable,
      summarizeCurrentSQL,
      rerunSummary,
      clearSampleForSource,
      clearSampleForWorkspaceTable,
      clearForDatasetLoad,
    }),
    [
      activeTab,
      tabResults,
      setTabResult,
      removeTabResult,
      sampleTarget,
      sampleResult,
      sampleOffset,
      loadingSample,
      sampleLabel,
      summaryTarget,
      summaryResult,
      samplePercent,
      loadingSummary,
      summaryLabel,
      errorMsg,
      loadSample,
      loadUCSample,
      loadWorkspaceTableSample,
      loadAttachedDBTableSample,
      pageSample,
      summarizeSource,
      summarizeUCTable,
      summarizeWorkspaceTable,
      summarizeAttachedDBTable,
      summarizeCurrentSQL,
      rerunSummary,
      clearSampleForSource,
      clearSampleForWorkspaceTable,
      clearForDatasetLoad,
    ],
  );
}

export type ResultsState = ReturnType<typeof useResultsState>;
