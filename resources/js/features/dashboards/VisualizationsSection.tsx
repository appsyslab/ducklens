import { LineChart } from 'lucide-react';
import { memo } from 'react';
import type { Visualization } from '../../types';

export interface VisualizationsSectionProps {
  visualizations: Visualization[];
  onOpen: (v: Visualization) => void;
}

function VisualizationsSection({ visualizations, onOpen }: VisualizationsSectionProps) {
  return (
    <>
      {visualizations.map((v) => (
        <div
          key={`viz-${v.id}`}
          className="group flex items-center justify-between rounded-lg border border-transparent hover:border-amber-500/30 hover:bg-amber-500/10 px-2 py-1.5 transition"
        >
          <button
            type="button"
            onClick={() => onOpen(v)}
            className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
          >
            <LineChart className="h-3.5 w-3.5 shrink-0 text-amber-400" />
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                {v.name}
              </p>
              <p className="truncate font-mono text-[10px] text-slate-400">
                {v.chart_type.toUpperCase()} · {v.x_column} / {v.y_column}
              </p>
            </div>
          </button>
        </div>
      ))}
    </>
  );
}

export default memo(VisualizationsSection);
