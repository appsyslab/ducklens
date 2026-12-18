import { useCallback, useEffect, useRef, useState } from 'react';
import type { Visualization } from '../../types';

export interface UseDashboardsOptions {
  workspaceId: number;
  initialVisualizations: Visualization[];
}

export function useDashboards({ workspaceId, initialVisualizations }: UseDashboardsOptions) {
  const [visualizations, setVisualizations] = useState<Visualization[]>(
    initialVisualizations ?? [],
  );
  const [activeSavedViz, setActiveSavedViz] = useState<Visualization | null>(null);

  const initialVizRef = useRef(initialVisualizations);
  initialVizRef.current = initialVisualizations;
  const isFirstMount = useRef(true);
  useEffect(() => {
    if (isFirstMount.current) {
      isFirstMount.current = false;
      return;
    }
    setVisualizations(initialVizRef.current ?? []);
    setActiveSavedViz(null);
  }, [workspaceId]);

  const handleVisualizationSaved = useCallback((v: Visualization) => {
    setVisualizations((prev) => [v, ...prev]);
    setActiveSavedViz(v);
  }, []);

  const handleVisualizationDeleted = useCallback((id: number) => {
    setVisualizations((prev) => prev.filter((v) => v.id !== id));
    setActiveSavedViz((curr) => (curr?.id === id ? null : curr));
  }, []);

  return {
    visualizations,
    setVisualizations,
    activeSavedViz,
    setActiveSavedViz,
    handleVisualizationSaved,
    handleVisualizationDeleted,
  };
}
