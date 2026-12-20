import { useCallback, useEffect, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type {
  Contract,
  ContractRun,
  ContractRunResult,
  DiffTarget,
  SummaryResult,
} from '../../types';
import type { ActiveTarget } from '../workbench/types';

export function activeTargetToDiffTarget(target: ActiveTarget, sql: string): DiffTarget {
  switch (target.kind) {
    case 'source':
      return { kind: 'source', name: target.source.name };
    case 'workspace_table':
      return { kind: 'workspace_table', schema: target.schema, table: target.table };
    case 'uc':
      return { kind: 'uc', catalog: target.conn.name, schema: target.schema, table: target.table };
    case 'db_table':
      return { kind: 'workspace_table', schema: target.schema, table: target.table };
    case 'sql':
      return { kind: 'sql', sql };
  }
}

export interface UseContractsOptions {
  workspaceId: number;
  initialContracts?: Contract[];
}

export function useContracts({ workspaceId, initialContracts = [] }: UseContractsOptions) {
  const [contracts, setContracts] = useState<Contract[]>(initialContracts);
  const [activeContract, setActiveContract] = useState<Contract | null>(null);
  const [name, setName] = useState('');
  const [yamlSpec, setYamlSpec] = useState('');
  const [targetJson, setTargetJson] = useState('');
  const [runResult, setRunResult] = useState<ContractRunResult | null>(null);
  const [runs, setRuns] = useState<ContractRun[]>([]);
  const [saving, setSaving] = useState(false);
  const [running, setRunning] = useState(false);
  const [generating, setGenerating] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setContracts(initialContracts);
    setActiveContract(null);
    setName('');
    setYamlSpec('');
    setTargetJson('');
    setRunResult(null);
    setRuns([]);
    setError(null);
  }, [workspaceId]);

  const fetchRuns = useCallback(async (contractId: number) => {
    const res = await apiFetch<{ runs?: ContractRun[]; error?: string }>(
      `/contracts/${contractId}/runs`,
    );
    if (res.ok && res.data.runs) {
      setRuns(res.data.runs);
    }
  }, []);

  const loadContract = useCallback(
    (contract: Contract) => {
      setActiveContract(contract);
      setName(contract.name);
      setYamlSpec(contract.yaml_spec);
      setTargetJson(contract.target_json);
      setRunResult(null);
      setError(null);
      void fetchRuns(contract.id);
    },
    [fetchRuns],
  );

  const newContract = useCallback(() => {
    setActiveContract(null);
    setName('');
    setYamlSpec('');
    setTargetJson('');
    setRunResult(null);
    setRuns([]);
    setError(null);
  }, []);

  const generateFromSummary = useCallback(
    async (contractName: string, target: DiffTarget, summary: SummaryResult): Promise<boolean> => {
      setGenerating(true);
      setError(null);
      const res = await apiFetch<{ yaml?: string; error?: string }>(
        `/workspaces/${workspaceId}/contracts/generate`,
        {
          method: 'POST',
          body: JSON.stringify({ name: contractName, target, summary }),
        },
      );
      setGenerating(false);
      if (!res.ok || res.data.error || !res.data.yaml) {
        setError(res.data.error ?? 'Failed to generate contract from summary.');
        return false;
      }
      setActiveContract(null);
      setName(contractName);
      setTargetJson(JSON.stringify(target));
      setYamlSpec(res.data.yaml);
      setRunResult(null);
      setRuns([]);
      return true;
    },
    [workspaceId],
  );

  const saveContract = useCallback(async (): Promise<Contract | null> => {
    if (!name.trim() || !yamlSpec.trim()) {
      setError('Contract name and YAML spec are required.');
      return null;
    }
    setSaving(true);
    setError(null);
    const url = activeContract
      ? `/contracts/${activeContract.id}`
      : `/workspaces/${workspaceId}/contracts`;
    const method = activeContract ? 'PUT' : 'POST';
    const res = await apiFetch<Contract & { error?: string }>(url, {
      method,
      body: JSON.stringify({
        name: name.trim(),
        target_json: targetJson,
        yaml_spec: yamlSpec,
      }),
    });
    setSaving(false);
    if (!res.ok || res.data.error) {
      setError(res.data.error ?? 'Failed to save contract.');
      return null;
    }
    const saved = res.data;
    setActiveContract(saved);
    setContracts((prev) => {
      const idx = prev.findIndex((c) => c.id === saved.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [saved, ...prev];
    });
    return saved;
  }, [activeContract, name, targetJson, workspaceId, yamlSpec]);

  const runContract = useCallback(
    async (contractId?: number) => {
      let targetId = contractId ?? activeContract?.id;
      if (!targetId) {
        const saved = await saveContract();
        if (!saved) return;
        targetId = saved.id;
      }
      setRunning(true);
      setError(null);
      const res = await apiFetch<{
        contract?: Contract;
        run?: ContractRun;
        result?: ContractRunResult;
        error?: string;
      }>(`/contracts/${targetId}/run`, {
        method: 'POST',
      });
      setRunning(false);
      if (!res.ok || res.data.error || !res.data.result) {
        setError(res.data.error ?? 'Failed to run contract checks.');
        return;
      }
      setRunResult(res.data.result);
      if (res.data.contract) {
        const updated = res.data.contract;
        setActiveContract(updated);
        setContracts((prev) => prev.map((c) => (c.id === updated.id ? updated : c)));
      }
      if (res.data.run) {
        setRuns((prev) => [res.data.run!, ...prev]);
      }
    },
    [activeContract, saveContract],
  );

  const deleteContract = useCallback(
    async (id: number) => {
      const res = await apiFetch<{ deleted?: boolean; error?: string }>(`/contracts/${id}`, {
        method: 'DELETE',
      });
      if (!res.ok || res.data.error) {
        setError(res.data.error ?? 'Failed to delete contract.');
        return;
      }
      setContracts((prev) => prev.filter((c) => c.id !== id));
      if (activeContract?.id === id) {
        newContract();
      }
    },
    [activeContract, newContract],
  );

  return {
    contracts,
    activeContract,
    name,
    setName,
    yamlSpec,
    setYamlSpec,
    targetJson,
    setTargetJson,
    runResult,
    runs,
    saving,
    running,
    generating,
    error,
    setError,
    generateFromSummary,
    saveContract,
    runContract,
    loadContract,
    newContract,
    deleteContract,
    fetchRuns,
  };
}

export type ContractsController = ReturnType<typeof useContracts>;
