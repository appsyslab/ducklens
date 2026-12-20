import { Plus } from 'lucide-react';
import { memo } from 'react';
import type { Contract, DataDiff, Notebook, SavedQuery, Visualization } from '../../types';
import ContractsSection from '../contracts/ContractsSection';
import DataDiffsSection from '../diff/DataDiffsSection';
import VisualizationsSection from '../dashboards/VisualizationsSection';
import NotebooksSection from '../notebooks/NotebooksSection';
import SavedQueriesSection from '../sql/SavedQueriesSection';

export interface WorkbenchAssetsSectionProps {
  workspaceName: string;
  notebooks: Notebook[];
  activeNotebookId: number | null;
  isNotebooksTabActive: boolean;
  savedQueries: SavedQuery[];
  visualizations: Visualization[];
  dataDiffs?: DataDiff[];
  contracts?: Contract[];
  onOpenNotebook: (nb: Notebook | null) => void;
  onDeleteNotebook: (id: number) => void;
  onOpenSavedQuery: (sq: SavedQuery) => void;
  onDeleteSavedQuery: (id: number) => void;
  onOpenSavedVisualization: (v: Visualization) => void;
  onOpenDataDiff?: (diff: DataDiff) => void;
  onDeleteDataDiff?: (id: number) => void;
  onOpenContract?: (contract: Contract) => void;
  onDeleteContract?: (id: number) => void;
}

function WorkbenchAssetsSection({
  workspaceName,
  notebooks,
  activeNotebookId,
  isNotebooksTabActive,
  savedQueries,
  visualizations,
  dataDiffs = [],
  contracts = [],
  onOpenNotebook,
  onDeleteNotebook,
  onOpenSavedQuery,
  onDeleteSavedQuery,
  onOpenSavedVisualization,
  onOpenDataDiff,
  onDeleteDataDiff,
  onOpenContract,
  onDeleteContract,
}: WorkbenchAssetsSectionProps) {
  const totalAssets =
    savedQueries.length + visualizations.length + notebooks.length + dataDiffs.length + contracts.length;

  return (
    <div className="p-3 space-y-2.5">
      <div className="flex items-center justify-between">
        <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-indigo-600 dark:text-indigo-400">
          Workspace Assets ({totalAssets})
        </span>
        <button
          type="button"
          onClick={() => onOpenNotebook(null)}
          className="inline-flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-500/10 hover:bg-indigo-500/20 px-2 py-0.5 text-[10px] font-semibold text-indigo-700 dark:text-indigo-300 cursor-pointer"
        >
          <Plus className="h-3 w-3" />
          Notebook
        </button>
      </div>

      {totalAssets === 0 ? (
        <p className="text-[11px] text-slate-500 dark:text-slate-400">
          Save queries, visualizations, or Jupyter notebooks in{' '}
          <span className="font-semibold text-slate-700 dark:text-slate-200">
            {workspaceName}
          </span>
          .
        </p>
      ) : (
        <div className="space-y-1.5">
          <NotebooksSection
            notebooks={notebooks}
            activeNotebookId={activeNotebookId}
            isNotebooksTabActive={isNotebooksTabActive}
            onOpen={onOpenNotebook}
            onDelete={onDeleteNotebook}
          />
          <SavedQueriesSection
            savedQueries={savedQueries}
            onOpen={onOpenSavedQuery}
            onDelete={onDeleteSavedQuery}
          />
          <VisualizationsSection
            visualizations={visualizations}
            onOpen={onOpenSavedVisualization}
          />
          {onOpenDataDiff && onDeleteDataDiff && (
            <DataDiffsSection
              dataDiffs={dataDiffs}
              onOpen={onOpenDataDiff}
              onDelete={onDeleteDataDiff}
            />
          )}
          {onOpenContract && onDeleteContract && (
            <ContractsSection
              contracts={contracts}
              onOpen={onOpenContract}
              onDelete={onDeleteContract}
            />
          )}
        </div>
      )}
    </div>
  );
}

export default memo(WorkbenchAssetsSection);
