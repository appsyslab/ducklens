import { ShieldCheck, Trash2 } from 'lucide-react';
import { memo } from 'react';
import type { Contract } from '../../types';

export interface ContractsSectionProps {
  contracts: Contract[];
  onOpen: (contract: Contract) => void;
  onDelete: (id: number) => void;
}

const statusDot: Record<Contract['last_status'], string> = {
  passed: 'bg-emerald-500',
  warn: 'bg-amber-500',
  failed: 'bg-rose-500',
  '': 'bg-slate-400',
};

function ContractsSection({ contracts, onOpen, onDelete }: ContractsSectionProps) {
  return (
    <>
      {contracts.map((contract) => (
        <div
          key={`contract-${contract.id}`}
          className="group flex items-center justify-between rounded-lg border border-transparent hover:border-cyan-500/30 hover:bg-cyan-500/10 px-2 py-1.5 transition"
        >
          <button
            type="button"
            onClick={() => onOpen(contract)}
            className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
          >
            <ShieldCheck className="h-3.5 w-3.5 shrink-0 text-cyan-500 dark:text-cyan-400" />
            <div className="min-w-0">
              <p className="truncate text-xs font-medium text-slate-900 dark:text-white">
                {contract.name}
              </p>
              <p className="flex items-center gap-1.5 truncate font-mono text-[10px] text-slate-400">
                <span className={`inline-block h-1.5 w-1.5 rounded-full ${statusDot[contract.last_status]}`} />
                {contract.last_status || 'not run'}
              </p>
            </div>
          </button>
          <button
            type="button"
            onClick={() => onDelete(contract.id)}
            aria-label={`Delete ${contract.name}`}
            className="rounded p-0.5 text-slate-400 hover:text-rose-400 opacity-0 group-hover:opacity-100 cursor-pointer"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      ))}
    </>
  );
}

export default memo(ContractsSection);
