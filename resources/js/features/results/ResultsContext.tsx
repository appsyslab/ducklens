import { createContext, useContext, useMemo, type ReactNode } from 'react';
import type { QueryResult } from '../../types';
import type { ResultsState } from './useResultsState';

export interface ResultsContextValue extends ResultsState {
  queryResult: QueryResult | null;
}

const ResultsContext = createContext<ResultsContextValue | null>(null);

export interface ResultsProviderProps {
  state: ResultsState;
  activeSqlTabId: string;
  children: ReactNode;
}

export function ResultsProvider({ state, activeSqlTabId, children }: ResultsProviderProps) {
  const queryResult = state.tabResults[activeSqlTabId] ?? null;

  const value = useMemo<ResultsContextValue>(
    () => ({
      ...state,
      queryResult,
    }),
    [state, queryResult],
  );

  return <ResultsContext.Provider value={value}>{children}</ResultsContext.Provider>;
}

export function useResultsContext(): ResultsContextValue {
  const ctx = useContext(ResultsContext);
  if (!ctx) {
    throw new Error('useResultsContext must be used within a ResultsProvider');
  }
  return ctx;
}
