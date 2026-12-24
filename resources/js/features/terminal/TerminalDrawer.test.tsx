import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DataSource, WorkspaceTableInfo } from '../../types';
import TerminalDrawer from './TerminalDrawer';
import { formatAsciiTable } from './useTerminal';

const sampleSources: DataSource[] = [
  {
    id: 1,
    user_id: 1,
    workspace_id: 1,
    name: 'orders',
    path: '/data/orders.parquet',
    source_type: 'local',
    format: 'parquet',
    s3_profile_id: null,
    options_json: '{}',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
];

const sampleTables: WorkspaceTableInfo[] = [
  {
    schema: 'main',
    name: 'events',
    type: 'TABLE',
    row_count: 42,
    columns: [
      { name: 'id', type: 'INTEGER' },
      { name: 'kind', type: 'VARCHAR' },
    ],
  },
];

describe('formatAsciiTable', () => {
  it('formats columns and rows with aligned ASCII borders', () => {
    const out = formatAsciiTable(
      ['id', 'name'],
      [
        [1, 'alice'],
        [2, null],
      ],
    );
    expect(out).toContain('+----+-------+');
    expect(out).toContain('| id | name  |');
    expect(out).toContain('| 1  | alice |');
    expect(out).toContain('| 2  | NULL  |');
  });
});

describe('TerminalDrawer', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('toggles open via button and Ctrl+` shortcut, and executes meta-commands', async () => {
    render(
      <TerminalDrawer
        workspaceId={1}
        sources={sampleSources}
        workspaceTables={sampleTables}
      />,
    );

    expect(screen.queryByRole('region', { name: 'DuckDB Terminal' })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }));
    expect(screen.getByRole('region', { name: 'DuckDB Terminal' })).toBeInTheDocument();

    const input = screen.getByLabelText('Terminal command input');

    // .help
    fireEvent.change(input, { target: { value: '.help' } });
    fireEvent.submit(input.closest('form')!);
    expect(screen.getByText(/Meta-commands:/)).toBeInTheDocument();

    // .tables
    fireEvent.change(input, { target: { value: '.tables' } });
    fireEvent.submit(input.closest('form')!);
    expect(screen.getByText(/main\.events/)).toBeInTheDocument();

    // .sources
    fireEvent.change(input, { target: { value: '.sources' } });
    fireEvent.submit(input.closest('form')!);
    expect(screen.getByText(/\/data\/orders\.parquet/)).toBeInTheDocument();

    // .schema events
    fireEvent.change(input, { target: { value: '.schema events' } });
    fireEvent.submit(input.closest('form')!);
    expect(screen.getByText(/VARCHAR/)).toBeInTheDocument();

    // Up/Down history navigation
    fireEvent.keyDown(input, { key: 'ArrowUp' });
    expect(input).toHaveValue('.schema events');
    fireEvent.keyDown(input, { key: 'ArrowUp' });
    expect(input).toHaveValue('.sources');
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(input).toHaveValue('.schema events');
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(input).toHaveValue('');

    // .clear
    fireEvent.change(input, { target: { value: '.clear' } });
    fireEvent.submit(input.closest('form')!);
    expect(screen.queryByText(/main\.events/)).not.toBeInTheDocument();

    // Close with Escape, reopen with Ctrl+`
    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.queryByRole('region', { name: 'DuckDB Terminal' })).not.toBeInTheDocument();

    fireEvent.keyDown(window, { key: '`', ctrlKey: true });
    expect(screen.getByRole('region', { name: 'DuckDB Terminal' })).toBeInTheDocument();
  });

  it('executes SQL against /queries/execute and renders tabular output', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          result: {
            columns: [
              { name: 'answer', type: 'INTEGER' },
              { name: 'label', type: 'VARCHAR' },
            ],
            rows: [[42, 'ok']],
            row_count: 1,
            truncated: false,
            duration_ms: 3,
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const onQuerySucceeded = vi.fn();
    render(
      <TerminalDrawer
        workspaceId={7}
        sources={sampleSources}
        workspaceTables={sampleTables}
        onQuerySucceeded={onQuerySucceeded}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }));
    const input = screen.getByLabelText('Terminal command input');
    fireEvent.change(input, { target: { value: 'SELECT 42 AS answer, \'ok\' AS label' } });
    fireEvent.submit(input.closest('form')!);

    await waitFor(() => {
      expect(screen.getByText(/\| 42/)).toBeInTheDocument();
    });
    expect(screen.getByText(/1 row · 3 ms/)).toBeInTheDocument();
    expect(onQuerySucceeded).toHaveBeenCalledTimes(1);

    expect(fetchSpy).toHaveBeenCalledWith(
      '/queries/execute',
      expect.objectContaining({
        method: 'POST',
        credentials: 'same-origin',
      }),
    );
  });

  it('shows query errors from /queries/execute', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(JSON.stringify({ error: 'Binder Error: bad column' }), {
        status: 422,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    render(
      <TerminalDrawer
        workspaceId={1}
        sources={[]}
        workspaceTables={[]}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Open Terminal' }));
    const input = screen.getByLabelText('Terminal command input');
    fireEvent.change(input, { target: { value: 'SELECT nope' } });
    fireEvent.submit(input.closest('form')!);

    await waitFor(() => {
      expect(screen.getByText('Binder Error: bad column')).toBeInTheDocument();
    });
  });
});
