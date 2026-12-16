import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as csrf from '../../lib/csrf';
import type { StorageStats } from '../../types';
import { formatStorageBytes, useWorkspaceStorage } from './useWorkspaceStorage';

const baseStats: StorageStats = {
  workspace_id: 1,
  mode: 'local',
  used_bytes: 2048,
  quota_bytes: 1024 * 1024,
  free_disk_bytes: 1024 * 1024 * 1024,
  min_free_disk_bytes: 1024 * 1024,
  location: '/tmp/ws1.duckdb',
  can_compact: true,
  can_reset: true,
};

describe('useWorkspaceStorage', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('formats storage byte values across units', () => {
    expect(formatStorageBytes(0)).toBe('0 B');
    expect(formatStorageBytes(512)).toBe('512 B');
    expect(formatStorageBytes(2048)).toBe('2.0 KB');
    expect(formatStorageBytes(5 * 1024 * 1024)).toBe('5.0 MB');
    expect(formatStorageBytes(2 * 1024 * 1024 * 1024)).toBe('2.00 GB');
  });

  it('compacts workspace storage and sets notice', async () => {
    const compacted: StorageStats = { ...baseStats, used_bytes: 1024 };
    vi.spyOn(csrf, 'apiFetch').mockResolvedValue({
      ok: true,
      status: 200,
      data: compacted,
    });

    const { result } = renderHook(() =>
      useWorkspaceStorage({
        workspaceId: 1,
        workspaceName: 'Analytics',
        initialStorageStats: baseStats,
      }),
    );

    await act(async () => {
      await result.current.compactWorkspaceStorage();
    });

    expect(result.current.storageStats.used_bytes).toBe(1024);
    expect(result.current.storageNotice).toContain('Compacted');
  });

  it('respects confirm dialog when resetting storage and notifies onResetComplete', async () => {
    const resetStats: StorageStats = { ...baseStats, used_bytes: 0 };
    const apiSpy = vi.spyOn(csrf, 'apiFetch').mockResolvedValue({
      ok: true,
      status: 200,
      data: resetStats,
    });
    const confirmSpy = vi.spyOn(window, 'confirm');
    const onResetComplete = vi.fn();

    const { result } = renderHook(() =>
      useWorkspaceStorage({
        workspaceId: 1,
        workspaceName: 'Analytics',
        initialStorageStats: baseStats,
        onResetComplete,
      }),
    );

    confirmSpy.mockReturnValueOnce(false);
    await act(async () => {
      await result.current.resetWorkspaceStorage();
    });
    expect(apiSpy).not.toHaveBeenCalled();

    confirmSpy.mockReturnValueOnce(true);
    await act(async () => {
      await result.current.resetWorkspaceStorage();
    });
    expect(apiSpy).toHaveBeenCalledWith('/workspaces/1/storage/reset', { method: 'POST' });
    expect(result.current.storageStats.used_bytes).toBe(0);
    expect(onResetComplete).toHaveBeenCalledTimes(1);
  });
});
