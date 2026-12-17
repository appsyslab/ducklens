import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type { Notebook } from '../../types';

export interface UseNotebooksOptions {
  workspaceId: number;
  initialNotebooks: Notebook[];
}

export function useNotebooks({ workspaceId, initialNotebooks }: UseNotebooksOptions) {
  const [notebooks, setNotebooks] = useState<Notebook[]>(initialNotebooks ?? []);
  const [activeNotebook, setActiveNotebook] = useState<Notebook | null>(
    initialNotebooks?.[0] ?? null,
  );

  const initialNotebooksRef = useRef(initialNotebooks);
  initialNotebooksRef.current = initialNotebooks;
  const isFirstMount = useRef(true);
  useEffect(() => {
    if (isFirstMount.current) {
      isFirstMount.current = false;
      return;
    }
    const next = initialNotebooksRef.current ?? [];
    setNotebooks(next);
    setActiveNotebook(next[0] ?? null);
  }, [workspaceId]);

  const handleNotebookSaved = useCallback((nb: Notebook, isNew: boolean) => {
    setActiveNotebook(nb);
    if (isNew) {
      setNotebooks((prev) => [nb, ...prev]);
    } else {
      setNotebooks((prev) => prev.map((n) => (n.id === nb.id ? nb : n)));
    }
  }, []);

  const deleteNotebook = useCallback(async (id: number) => {
    const res = await apiFetch(`/notebooks/${id}`, { method: 'DELETE' });
    if (res.ok) {
      setNotebooks((prev) => prev.filter((n) => n.id !== id));
      setActiveNotebook((curr) => (curr?.id === id ? null : curr));
    }
  }, []);

  return {
    notebooks,
    activeNotebook,
    setActiveNotebook,
    handleNotebookSaved,
    deleteNotebook,
  };
}
