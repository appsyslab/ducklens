import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { memo, useCallback, useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { QueryResult, Workspace } from '../../types';
import { ResultsProvider } from '../results/ResultsContext';
import ResultsPane from '../results/ResultsPane';
import { useResultsState } from '../results/useResultsState';
import { SqlProvider } from '../sql/SqlContext';
import SqlWorkspacePane from '../sql/SqlWorkspacePane';
import { useSqlWorkbench } from '../sql/useSqlWorkbench';

let dataGridRenders = 0;
let sqlEditorRenders = 0;

vi.mock('../../components/DataGrid', () => ({
  default: memo(function MockDataGrid({
    rows,
  }: {
    columns: unknown[];
    rows: unknown[][];
    emptyMessage?: string;
  }) {
    dataGridRenders += 1;
    return <div data-testid="mock-datagrid">rows:{rows.length}</div>;
  }),
}));

vi.mock('../../components/SqlEditor', () => ({
  default: memo(function MockSqlEditor({
    value,
    onChange,
  }: {
    value: string;
    onChange: (next: string) => void;
    onRun: (sql: string) => void;
    onSelectionChange?: (selected: string) => void;
    schema: Record<string, string[]>;
    dark: boolean;
  }) {
    sqlEditorRenders += 1;
    return (
      <textarea
        data-testid="mock-sqleditor"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }),
}));

const EMPTY_SCHEMA: Record<string, string[]> = {};
const EMPTY_VIZ: never[] = [];
const EMPTY_NB: never[] = [];
const EMPTY_SAVED: never[] = [];
const EMPTY_HISTORY: never[] = [];
const noop = () => {};

const workspace: Workspace = {
  id: 1,
  user_id: 1,
  name: 'Main',
  description: '',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const sampleQueryResult: QueryResult = {
  columns: [{ name: 'id', type: 'INTEGER' }],
  rows: [[1], [2]],
  row_count: 2,
  duration_ms: 5,
  truncated: false,
};

function Harness() {
  const [modalOpen, setModalOpen] = useState(false);

  const resultsState = useResultsState({ workspaceId: workspace.id });
  const sqlState = useSqlWorkbench({
    workspaceId: workspace.id,
    initialSavedQueries: EMPTY_SAVED,
    initialHistory: EMPTY_HISTORY,
    onQueryResult: resultsState.setTabResult,
    onTabClosed: resultsState.removeTabResult,
  });

  const handleSummarizeSql = useCallback(() => {}, []);
  const handleRerunSummary = useCallback(() => {}, []);

  return (
    <ResultsProvider state={resultsState} activeSqlTabId={sqlState.activeSqlTabId}>
      <SqlProvider state={sqlState}>
        <button type="button" onClick={() => setModalOpen((v) => !v)}>
          Toggle Modal ({modalOpen ? 'open' : 'closed'})
        </button>
        <button
          type="button"
          onClick={() => resultsState.setTabResult(sqlState.activeSqlTabId, sampleQueryResult)}
        >
          Push Result
        </button>

        <SqlWorkspacePane
          workspaceId={workspace.id}
          visible={true}
          schemaMap={EMPTY_SCHEMA}
          dark={true}
          loadingSummary={resultsState.loadingSummary}
          onSummarizeSql={handleSummarizeSql}
        />

        <ResultsPane
          activeWorkspace={workspace}
          sourcesCount={0}
          savedQueriesCount={0}
          visualizations={EMPTY_VIZ}
          activeSavedViz={null}
          notebooks={EMPTY_NB}
          activeNotebook={null}
          onVisualizationSaved={noop}
          onVisualizationDeleted={noop}
          onOpenSavedVisualization={noop}
          onVisualizationsRefreshed={noop}
          onNotebookSaved={noop}
          onNewNotebook={noop}
          onRerunSummary={handleRerunSummary}
        />
      </SqlProvider>
    </ResultsProvider>
  );
}

describe('Workbench render isolation', () => {
  beforeEach(() => {
    localStorage.clear();
    dataGridRenders = 0;
    sqlEditorRenders = 0;
  });

  it('isolates DataGrid from SQL edits and modal toggles, and SqlEditor from result updates and modal toggles', async () => {
    render(<Harness />);

    const editor = await waitFor(() => screen.getByTestId('mock-sqleditor'));
    expect(screen.getByTestId('mock-datagrid')).toHaveTextContent('rows:0');

    const initialGridRenders = dataGridRenders;
    const initialEditorRenders = sqlEditorRenders;

    // 1. Typing in SQL editor must NOT re-render DataGrid
    act(() => {
      fireEvent.change(editor, { target: { value: 'SELECT 42;' } });
    });
    expect(sqlEditorRenders).toBeGreaterThan(initialEditorRenders);
    expect(dataGridRenders).toBe(initialGridRenders);

    const editorRendersAfterTyping = sqlEditorRenders;

    // 2. Pushing new query results must re-render DataGrid, but NOT SqlEditor
    act(() => {
      fireEvent.click(screen.getByRole('button', { name: 'Push Result' }));
    });
    expect(screen.getByTestId('mock-datagrid')).toHaveTextContent('rows:2');
    expect(dataGridRenders).toBe(initialGridRenders + 1);
    expect(sqlEditorRenders).toBe(editorRendersAfterTyping);

    const gridRendersAfterResult = dataGridRenders;

    // 3. Toggling unrelated modal state in parent must NOT re-render DataGrid or SqlEditor
    act(() => {
      fireEvent.click(screen.getByRole('button', { name: /Toggle Modal/ }));
    });
    expect(screen.getByRole('button', { name: 'Toggle Modal (open)' })).toBeInTheDocument();
    expect(dataGridRenders).toBe(gridRendersAfterResult);
    expect(sqlEditorRenders).toBe(editorRendersAfterTyping);
  });
});
