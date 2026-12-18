import { createContext, useContext, useMemo, type ReactNode } from 'react';
import type { SqlWorkbenchState } from './useSqlWorkbench';

const SqlContext = createContext<SqlWorkbenchState | null>(null);

export interface SqlProviderProps {
  state: SqlWorkbenchState;
  children: ReactNode;
}

export function SqlProvider({ state, children }: SqlProviderProps) {
  const value = useMemo(() => state, [state]);
  return <SqlContext.Provider value={value}>{children}</SqlContext.Provider>;
}

export function useSqlContext(): SqlWorkbenchState {
  const ctx = useContext(SqlContext);
  if (!ctx) {
    throw new Error('useSqlContext must be used within a SqlProvider');
  }
  return ctx;
}
