import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type { StorageStats } from '../../types';

export function formatStorageBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const kb = 1024;
  const mb = kb * 1024;
  const gb = mb * 1024;
  if (bytes >= gb) return `${(bytes / gb).toFixed(2)} GB`;
  if (bytes >= mb) return `${(bytes / mb).toFixed(1)} MB`;
  if (bytes >= kb) return `${(bytes / kb).toFixed(1)} KB`;
  return `${bytes} B`;
}

export interface UseWorkspaceStorageOptions {
  workspaceId: number;
  workspaceName: string;
  initialStorageStats: StorageStats;
  onError?: (msg: string | null) => void;
  onResetComplete?: () => void;
}

export function useWorkspaceStorage({
  workspaceId,
  workspaceName,
  initialStorageStats,
  onError,
  onResetComplete,
}: UseWorkspaceStorageOptions) {
  const [storageStats, setStorageStats] = useState<StorageStats>(initialStorageStats);
  const [compactingStorage, setCompactingStorage] = useState(false);
  const [resettingStorage, setResettingStorage] = useState(false);
  const [storageNotice, setStorageNotice] = useState<string | null>(null);

  const onErrorRef = useRef(onError);
  const onResetCompleteRef = useRef(onResetComplete);
  onErrorRef.current = onError;
  onResetCompleteRef.current = onResetComplete;

  const initialStatsRef = useRef(initialStorageStats);
  initialStatsRef.current = initialStorageStats;
  const isFirstMount = useRef(true);
  useEffect(() => {
    if (isFirstMount.current) {
      isFirstMount.current = false;
      return;
    }
    setStorageStats(initialStatsRef.current);
    setStorageNotice(null);
  }, [workspaceId]);

  const refreshStorageStats = useCallback(async () => {
    const res = await apiFetch<StorageStats>(`/workspaces/${workspaceId}/storage`);
    if (res.ok) {
      setStorageStats(res.data);
    }
  }, [workspaceId]);

  const compactWorkspaceStorage = useCallback(async () => {
    setCompactingStorage(true);
    setStorageNotice(null);
    onErrorRef.current?.(null);
    const res = await apiFetch<StorageStats & { error?: string }>(
      `/workspaces/${workspaceId}/storage/compact`,
      { method: 'POST' },
    );
    setCompactingStorage(false);
    if (!res.ok) {
      onErrorRef.current?.(res.data.error ?? 'Failed to compact workspace database.');
      return;
    }
    setStorageStats(res.data);
    setStorageNotice('Compacted workspace DB (CHECKPOINT / VACUUM).');
  }, [workspaceId]);

  const resetWorkspaceStorage = useCallback(async () => {
    if (
      !window.confirm(
        `Reset local DuckDB database for "${workspaceName}"? Any tables created with CREATE TABLE in this workspace will be removed. Registered datasets and saved queries are not affected.`,
      )
    ) {
      return;
    }
    setResettingStorage(true);
    setStorageNotice(null);
    onErrorRef.current?.(null);
    const res = await apiFetch<StorageStats & { error?: string }>(
      `/workspaces/${workspaceId}/storage/reset`,
      { method: 'POST' },
    );
    setResettingStorage(false);
    if (!res.ok) {
      onErrorRef.current?.(res.data.error ?? 'Failed to reset workspace database.');
      return;
    }
    setStorageStats(res.data);
    setStorageNotice('Workspace DB reset to 0 B.');
    onResetCompleteRef.current?.();
  }, [workspaceId, workspaceName]);

  return {
    storageStats,
    compactingStorage,
    resettingStorage,
    storageNotice,
    refreshStorageStats,
    compactWorkspaceStorage,
    resetWorkspaceStorage,
  };
}
