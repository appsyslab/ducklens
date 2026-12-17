import { act, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { DataDiff, DiffResult } from '../../types';
import DataDiffView from './DataDiffView';
import { parseKeyColumnsInput, useDataDiff } from './useDataDiff';

const mockDiffResult: DiffResult = {
  left_columns: [
    { name: 'id', type: 'INTEGER' },
    { name: 'name', type: 'VARCHAR' },
    { name: 'amount', type: 'INTEGER' },
  ],
  right_columns: [
    { name: 'id', type: 'INTEGER' },
    { name: 'name', type: 'VARCHAR' },
    { name: 'amount', type: 'DOUBLE' },
    { name: 'region', type: 'VARCHAR' },
  ],
  schema_changes: [
    { column: 'amount', change_type: 'type_changed', left_type: 'INTEGER', right_type: 'DOUBLE' },
    { column: 'region', change_type: 'added', right_type: 'VARCHAR' },
  ],
  left_only_count: 2,
  right_only_count: 3,
  changed_row_count: 1,
  unchanged_row_count: 10,
  total_left_rows: 13,
  total_right_rows: 14,
  column_stats: [
    {
      column: 'amount',
      changed_rows: 1,
      changed_pct: 9.09,
      samples: [{ key: '42', before: 100, after: 125 }],
    },
  ],
  changed_rows_columns: [
    { name: '_diff_status', type: 'VARCHAR' },
    { name: 'id', type: 'INTEGER' },
    { name: 'amount (left)', type: 'INTEGER' },
    { name: 'amount (right)', type: 'DOUBLE' },
  ],
  changed_rows: [['changed', 42, 100, 125]],
  sample_pct: 100,
  duration_ms: 12,
};

describe('parseKeyColumnsInput', () => {
  it('splits comma-separated key columns and trims whitespace', () => {
    expect(parseKeyColumnsInput(' id , region , ')).toEqual(['id', 'region']);
    expect(parseKeyColumnsInput('')).toEqual([]);
  });
});

describe('useDataDiff', () => {
  it('loads a saved diff definition and runs diff against the API', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ result: mockDiffResult }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    const saved: DataDiff = {
      id: 7,
      user_id: 1,
      workspace_id: 5,
      name: 'Orders vs Staging',
      left_target_json: JSON.stringify({ kind: 'source', name: 'orders_prod' }),
      right_target_json: JSON.stringify({ kind: 'sql', sql: 'SELECT * FROM orders_stg' }),
      key_columns_json: JSON.stringify(['id']),
      sample_pct: 25,
      created_at: '2026-12-16T00:00:00Z',
      updated_at: '2026-12-16T00:00:00Z',
    };

    const { result } = renderHook(() =>
      useDataDiff({ workspaceId: 5, initialDataDiffs: [saved] }),
    );

    act(() => {
      result.current.loadDiff(saved);
    });
    expect(result.current.keyColumnsInput).toBe('id');
    expect(result.current.samplePct).toBe(25);
    expect(result.current.leftTarget).toEqual({ kind: 'source', name: 'orders_prod' });

    await act(async () => {
      await result.current.runDiff();
    });

    expect(fetchSpy).toHaveBeenCalledWith(
      '/workspaces/5/diffs/run',
      expect.objectContaining({ method: 'POST' }),
    );
    expect(result.current.result?.changed_row_count).toBe(1);
    fetchSpy.mockRestore();
  });
});

describe('DataDiffView', () => {
  it('renders KPI cards, schema diff badges, column stats, and changed rows grid', () => {
    const { result } = renderHook(() =>
      useDataDiff({ workspaceId: 1, initialDataDiffs: [] }),
    );

    const controller = {
      ...result.current,
      result: mockDiffResult,
      keyColumnsInput: 'id',
    };

    render(
      <DataDiffView
        diff={controller}
        sources={[]}
        workspaceTables={[]}
        ucConnections={[]}
        ucTables={{}}
      />,
    );

    expect(screen.getByText('Left-Only')).toBeInTheDocument();
    expect(screen.getByText('Right-Only')).toBeInTheDocument();
    expect(screen.getAllByText('Changed').length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText('Unchanged')).toBeInTheDocument();
    expect(screen.getByText('Schema Changes (2)')).toBeInTheDocument();
    expect(screen.getByText('INTEGER → DOUBLE')).toBeInTheDocument();
    expect(screen.getByText('Column Diff (1)')).toBeInTheDocument();
    expect(screen.getByText('9.1%')).toBeInTheDocument();
    expect(screen.getByText('Changed & Unmatched Rows (1)')).toBeInTheDocument();
    expect(fireEvent.click(screen.getByText('Run Diff'))).toBe(true);
  });
});
