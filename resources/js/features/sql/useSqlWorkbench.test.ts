import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { sqlTabsStorageKey } from '../../components/SqlTabBar';
import * as csrf from '../../lib/csrf';
import type { QueryResult, SavedQuery } from '../../types';
import { useSqlWorkbench } from './useSqlWorkbench';

describe('useSqlWorkbench', () => {
  beforeEach(() => {
    localStorage.clear();
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('creates, renames, switches, and closes SQL tabs and autosaves debounced to localStorage', () => {
    const onTabClosed = vi.fn();
    const { result } = renderHook(() =>
      useSqlWorkbench({
        workspaceId: 10,
        initialSavedQueries: [],
        initialHistory: [],
        onTabClosed,
      }),
    );

    expect(result.current.sqlTabs).toHaveLength(1);
    const firstId = result.current.activeSqlTabId;

    act(() => {
      result.current.setSql('SELECT 1;');
    });
    expect(result.current.sql).toBe('SELECT 1;');

    act(() => {
      result.current.createSqlTab();
    });
    expect(result.current.sqlTabs).toHaveLength(2);
    const secondId = result.current.activeSqlTabId;
    expect(secondId).not.toBe(firstId);

    act(() => {
      result.current.renameSqlTab(secondId, 'Revenue');
      result.current.setSql('SELECT 2;');
    });
    expect(result.current.activeSqlTab?.title).toBe('Revenue');

    act(() => {
      vi.advanceTimersByTime(300);
    });

    const saved = JSON.parse(localStorage.getItem(sqlTabsStorageKey(10)) ?? '{}');
    expect(saved.activeTabId).toBe(secondId);
    expect(saved.tabs).toHaveLength(2);
    expect(saved.tabs[1].title).toBe('Revenue');
    expect(saved.tabs[1].sql).toBe('SELECT 2;');

    act(() => {
      result.current.closeSqlTab(secondId);
    });
    expect(result.current.sqlTabs).toHaveLength(1);
    expect(result.current.activeSqlTabId).toBe(firstId);
    expect(onTabClosed).toHaveBeenCalledWith(secondId);
  });

  it('switches workspaces without clobbering the previous workspace saved tabs', () => {
    localStorage.setItem(
      sqlTabsStorageKey(1),
      JSON.stringify({
        tabs: [{ id: 'ws1-t1', title: 'WS1 Query', sql: 'SELECT 111;', updatedAt: 1 }],
        activeTabId: 'ws1-t1',
      }),
    );
    localStorage.setItem(
      sqlTabsStorageKey(2),
      JSON.stringify({
        tabs: [{ id: 'ws2-t1', title: 'WS2 Query', sql: 'SELECT 222;', updatedAt: 2 }],
        activeTabId: 'ws2-t1',
      }),
    );

    const { result, rerender } = renderHook(
      ({ workspaceId }) =>
        useSqlWorkbench({
          workspaceId,
          initialSavedQueries: [],
          initialHistory: [],
        }),
      { initialProps: { workspaceId: 1 } },
    );

    expect(result.current.sql).toBe('SELECT 111;');

    act(() => {
      result.current.setSql('SELECT 111_edited;');
    });

    // Switch workspace before debounce fires
    rerender({ workspaceId: 2 });
    expect(result.current.sql).toBe('SELECT 222;');

    act(() => {
      vi.advanceTimersByTime(300);
    });

    // Workspace 2 must still have its own query, not WS1's edited query
    const ws2Stored = JSON.parse(localStorage.getItem(sqlTabsStorageKey(2)) ?? '{}');
    expect(ws2Stored.tabs[0].sql).toBe('SELECT 222;');
  });

  it('executes SQL, emits results and DDL notifications, and opens saved queries', async () => {
    const ddlSql = 'CREATE TABLE foo AS SELECT 1 AS x;';
    const mockResult: QueryResult = {
      columns: [{ name: 'x', type: 'INTEGER' }],
      rows: [[1]],
      row_count: 1,
      duration_ms: 4,
      truncated: false,
    };

    vi.spyOn(csrf, 'apiFetch').mockResolvedValue({
      ok: true,
      status: 200,
      data: {
        result: mockResult,
        history: {
          id: 99,
          workspace_id: 1,
          sql: ddlSql,
          status: 'ok',
          row_count: 1,
          duration_ms: 4,
          error_message: '',
          created_at: '2026-01-01T00:00:00Z',
        },
      },
    });

    const onQueryResult = vi.fn();
    const onDdlExecuted = vi.fn();
    const onOpenSavedQueryResult = vi.fn();

    const { result } = renderHook(() =>
      useSqlWorkbench({
        workspaceId: 1,
        initialSavedQueries: [],
        initialHistory: [],
        onQueryResult,
        onDdlExecuted,
        onOpenSavedQueryResult,
      }),
    );

    act(() => {
      result.current.setSql(ddlSql);
    });

    await act(async () => {
      await result.current.runSQL();
    });

    expect(onQueryResult).toHaveBeenCalledWith(result.current.activeSqlTabId, mockResult);
    expect(onDdlExecuted).toHaveBeenCalledTimes(1);
    expect(result.current.history).toHaveLength(1);

    const sq: SavedQuery = {
      id: 7,
      user_id: 1,
      workspace_id: 1,
      name: 'Saved 1',
      sql: 'SELECT {{n|number:5}};',
      params_json: JSON.stringify([{ name: 'n', type: 'number', value: '42' }]),
      result_snapshot_json: JSON.stringify(mockResult),
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    };

    act(() => {
      result.current.openSavedQuery(sq);
    });

    expect(result.current.sql).toBe(sq.sql);
    expect(result.current.activeParams[0]?.value).toBe('42');
    expect(onOpenSavedQueryResult).toHaveBeenCalledWith(result.current.activeSqlTabId, mockResult);
  });
});
