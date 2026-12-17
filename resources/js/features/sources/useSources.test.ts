import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as csrf from '../../lib/csrf';
import type { DataSource } from '../../types';
import { isAttachedDBSource, isSourceReadOnly } from './helpers';
import { useSources } from './useSources';

const csvSource: DataSource = {
  id: 1,
  user_id: 1,
  workspace_id: 1,
  name: 'sales',
  source_type: 'local',
  format: 'csv',
  path: '/data/sales.csv',
  s3_profile_id: null,
  options_json: '{}',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const duckdbSource: DataSource = {
  id: 2,
  user_id: 1,
  workspace_id: 1,
  name: 'warehouse',
  source_type: 'local',
  format: 'duckdb',
  path: '/data/warehouse.duckdb',
  s3_profile_id: null,
  options_json: '{"read_only":true}',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

describe('sources helpers & useSources', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('detects attached DB sources and read_only option safely', () => {
    expect(isAttachedDBSource(csvSource)).toBe(false);
    expect(isAttachedDBSource(duckdbSource)).toBe(true);
    expect(isSourceReadOnly(duckdbSource)).toBe(true);
    expect(isSourceReadOnly({ ...duckdbSource, options_json: '{"read_only":false}' })).toBe(false);
    expect(isSourceReadOnly({ ...duckdbSource, options_json: 'invalid-json' })).toBe(true);
  });

  it('loads workspace tables, toggles attached DB expansion, and deletes sources', async () => {
    vi.spyOn(csrf, 'apiFetch').mockImplementation(async (url, init) => {
      if (url === '/workspaces/1/tables') {
        return { ok: true, status: 200, data: { tables: [] } };
      }
      if (url === '/schema?workspace_id=1') {
        return { ok: true, status: 200, data: { tables: { sales: ['id', 'amount'] } } };
      }
      if (url === '/sources/2/tables') {
        return {
          ok: true,
          status: 200,
          data: {
            tables: [{ schema: 'main', name: 'orders', type: 'TABLE', columns: ['id'] }],
          },
        };
      }
      if (url === '/sources/1' && init?.method === 'DELETE') {
        return { ok: true, status: 200, data: {} };
      }
      return { ok: true, status: 200, data: {} };
    });

    const onSourceDeleted = vi.fn();

    const { result } = renderHook(() =>
      useSources({
        workspaceId: 1,
        demoPath: '/demo.csv',
        initialSources: [csvSource, duckdbSource],
        initialS3Profiles: [],
        initialUCConnections: [],
        onSourceDeleted,
      }),
    );

    await waitFor(() => {
      expect(result.current.schemaMap).toEqual({ sales: ['id', 'amount'] });
    });

    await act(async () => {
      await result.current.toggleAttachedDB(duckdbSource);
    });
    expect(result.current.expandedDBSources[2]).toBe(true);
    expect(result.current.dbTablesBySource[2]).toHaveLength(1);

    act(() => {
      result.current.syncSourceWarnings([{ name: 'sales', error: 'file missing' }]);
    });
    expect(result.current.sourceWarningsByName.sales).toBe('file missing');

    await act(async () => {
      await result.current.deleteSource(csvSource);
    });
    expect(result.current.sources.map((s) => s.id)).toEqual([2]);
    expect(onSourceDeleted).toHaveBeenCalledWith(1);
  });
});
