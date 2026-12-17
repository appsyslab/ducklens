import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as csrf from '../../lib/csrf';
import type { DataSource, QueryResult, SummaryResult } from '../../types';
import { useResultsState } from './useResultsState';

const sampleSource: DataSource = {
  id: 5,
  user_id: 1,
  workspace_id: 1,
  name: 'demo_sales',
  source_type: 'local',
  format: 'csv',
  path: '/tmp/demo.csv',
  s3_profile_id: null,
  options_json: '{}',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

describe('useResultsState', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('tracks per-tab results, loads samples, and clears sample when source is deleted', async () => {
    const sampleData: QueryResult = {
      columns: [{ name: 'id', type: 'INTEGER' }],
      rows: [[1], [2]],
      row_count: 2,
      duration_ms: 3,
      truncated: false,
    };

    vi.spyOn(csrf, 'apiFetch').mockResolvedValue({
      ok: true,
      status: 200,
      data: sampleData,
    });

    const onSourceWarnings = vi.fn();
    const { result } = renderHook(() =>
      useResultsState({ workspaceId: 1, onSourceWarnings }),
    );

    act(() => {
      result.current.setTabResult('tab-1', sampleData);
    });
    expect(result.current.tabResults['tab-1']).toEqual(sampleData);

    await act(async () => {
      await result.current.loadSample(sampleSource, 0);
    });

    expect(result.current.activeTab).toBe('sample');
    expect(result.current.sampleResult).toEqual(sampleData);
    expect(result.current.sampleLabel).toBe('demo_sales');

    act(() => {
      result.current.clearSampleForSource(5);
    });
    expect(result.current.sampleTarget).toBeNull();
    expect(result.current.sampleResult).toBeNull();

    act(() => {
      result.current.removeTabResult('tab-1');
    });
    expect(result.current.tabResults['tab-1']).toBeUndefined();
  });

  it('summarizes a source and resets state on workspace switch', async () => {
    const summaryData: SummaryResult = {
      columns: [],
      duration_ms: 12,
      sample_percent: 50,
    };

    vi.spyOn(csrf, 'apiFetch').mockResolvedValue({
      ok: true,
      status: 200,
      data: summaryData,
    });

    const { result, rerender } = renderHook(
      ({ workspaceId }) => useResultsState({ workspaceId }),
      { initialProps: { workspaceId: 1 } },
    );

    await act(async () => {
      await result.current.summarizeSource(sampleSource, 50);
    });

    expect(result.current.activeTab).toBe('summarize');
    expect(result.current.summaryResult).toEqual(summaryData);
    expect(result.current.summaryLabel).toBe('demo_sales');

    rerender({ workspaceId: 2 });
    expect(result.current.summaryResult).toBeNull();
    expect(result.current.tabResults).toEqual({});
    expect(result.current.errorMsg).toBeNull();
  });
});
