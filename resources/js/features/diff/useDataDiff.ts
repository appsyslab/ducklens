import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type { DataDiff, DiffResult, DiffTarget } from '../../types';

export interface UseDataDiffOptions {
  workspaceId: number;
  initialDataDiffs: DataDiff[];
}

export function parseKeyColumnsInput(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

export function useDataDiff({ workspaceId, initialDataDiffs }: UseDataDiffOptions) {
  const [dataDiffs, setDataDiffs] = useState<DataDiff[]>(initialDataDiffs ?? []);
  const [leftTarget, setLeftTarget] = useState<DiffTarget>({ kind: 'source', name: '' });
  const [rightTarget, setRightTarget] = useState<DiffTarget>({ kind: 'source', name: '' });
  const [keyColumnsInput, setKeyColumnsInput] = useState('');
  const [samplePct, setSamplePct] = useState<number>(100);
  const [result, setResult] = useState<DiffResult | null>(null);
  const [running, setRunning] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const initialRef = useRef(initialDataDiffs);
  initialRef.current = initialDataDiffs;
  const isFirstMount = useRef(true);
  useEffect(() => {
    if (isFirstMount.current) {
      isFirstMount.current = false;
      return;
    }
    setDataDiffs(initialRef.current ?? []);
    setResult(null);
    setError(null);
  }, [workspaceId]);

  const runDiff = useCallback(async () => {
    const keys = parseKeyColumnsInput(keyColumnsInput);
    if (keys.length === 0) {
      setError('Enter at least one key column (comma-separated).');
      return;
    }
    setRunning(true);
    setError(null);
    try {
      const { ok, data } = await apiFetch<{ result?: DiffResult; error?: string; message?: string }>(
        `/workspaces/${workspaceId}/diffs/run`,
        {
          method: 'POST',
          body: JSON.stringify({
            left: leftTarget,
            right: rightTarget,
            key_columns: keys,
            sample_pct: samplePct,
          }),
        },
      );
      if (!ok) {
        setError(data?.error || data?.message || 'Failed to run data diff.');
        return;
      }
      setResult(data?.result ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to run data diff.');
    } finally {
      setRunning(false);
    }
  }, [workspaceId, leftTarget, rightTarget, keyColumnsInput, samplePct]);

  const saveDiff = useCallback(
    async (name: string) => {
      const trimmed = name.trim();
      const keys = parseKeyColumnsInput(keyColumnsInput);
      if (!trimmed) {
        setError('Provide a name to save this diff.');
        return false;
      }
      if (keys.length === 0) {
        setError('Enter at least one key column before saving.');
        return false;
      }
      setSaving(true);
      setError(null);
      try {
        const { ok, data } = await apiFetch<DataDiff & { error?: string; message?: string }>(
          `/workspaces/${workspaceId}/diffs`,
          {
            method: 'POST',
            body: JSON.stringify({
              name: trimmed,
              left_target_json: JSON.stringify(leftTarget),
              right_target_json: JSON.stringify(rightTarget),
              key_columns_json: JSON.stringify(keys),
              sample_pct: samplePct,
            }),
          },
        );
        if (!ok) {
          setError(data?.error || data?.message || 'Failed to save data diff.');
          return false;
        }
        setDataDiffs((prev) => [data as DataDiff, ...prev]);
        return true;
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to save data diff.');
        return false;
      } finally {
        setSaving(false);
      }
    },
    [workspaceId, leftTarget, rightTarget, keyColumnsInput, samplePct],
  );

  const loadDiff = useCallback((diff: DataDiff) => {
    try {
      const left = JSON.parse(diff.left_target_json) as DiffTarget;
      const right = JSON.parse(diff.right_target_json) as DiffTarget;
      const keys = JSON.parse(diff.key_columns_json) as string[];
      setLeftTarget(left);
      setRightTarget(right);
      setKeyColumnsInput(Array.isArray(keys) ? keys.join(', ') : '');
      setSamplePct(diff.sample_pct || 100);
      setError(null);
    } catch {
      setError('Saved diff definition could not be parsed.');
    }
  }, []);

  const deleteDiff = useCallback(async (id: number) => {
    const res = await apiFetch(`/diffs/${id}`, { method: 'DELETE' });
    if (res.ok) {
      setDataDiffs((prev) => prev.filter((d) => d.id !== id));
    }
  }, []);

  return {
    dataDiffs,
    leftTarget,
    setLeftTarget,
    rightTarget,
    setRightTarget,
    keyColumnsInput,
    setKeyColumnsInput,
    samplePct,
    setSamplePct,
    result,
    running,
    saving,
    error,
    runDiff,
    saveDiff,
    loadDiff,
    deleteDiff,
  };
}

export type DataDiffController = ReturnType<typeof useDataDiff>;
