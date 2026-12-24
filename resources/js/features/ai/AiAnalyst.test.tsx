import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import AiAnalystDrawer from './AiAnalystDrawer';
import { useAiAnalyst } from './useAiAnalyst';

function Harness({
  onApplySql,
  initialFixError,
}: {
  onApplySql: (sql: string) => void;
  initialFixError?: { sql: string; error: string };
}) {
  const controller = useAiAnalyst({
    workspaceId: 7,
    getActiveSql: () => 'SELECT * FROM orders',
    getLastError: () => null,
  });

  return (
    <div>
      {initialFixError && (
        <button
          type="button"
          onClick={() => void controller.fixSQL(initialFixError.sql, initialFixError.error)}
        >
          Trigger Fix
        </button>
      )}
      <AiAnalystDrawer
        open
        controller={controller}
        onClose={() => {}}
        onApplySql={onApplySql}
      />
    </div>
  );
}

describe('AiAnalystDrawer', () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it('sends a message, displays tool-call trace, and applies suggested SQL', async () => {
    const onApplySql = vi.fn();
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({
          reply: 'Here is the revenue breakdown.',
          provider: 'ollama',
          model: 'llama3.1',
          suggested_sql: 'SELECT region, SUM(revenue) AS total FROM orders GROUP BY 1',
          tool_calls: [
            {
              id: 'call_1',
              name: 'describe_sources',
              arguments: '{}',
              result_json: '{"sources":[{"name":"orders"}]}',
            },
          ],
        }),
      }),
    );

    render(<Harness onApplySql={onApplySql} />);

    fireEvent.change(screen.getByPlaceholderText(/Ask about your tables/i), {
      target: { value: 'Show revenue by region' },
    });
    fireEvent.click(screen.getByRole('button', { name: /Send message/i }));

    await waitFor(() => {
      expect(screen.getByText('Here is the revenue breakdown.')).toBeTruthy();
    });

    // Tool-call trace is rendered and expandable.
    fireEvent.click(screen.getByText(/1 tool call/i));
    expect(screen.getByText('describe_sources')).toBeTruthy();

    // One-click Apply SQL action.
    fireEvent.click(screen.getByRole('button', { name: 'Apply SQL' }));
    expect(onApplySql).toHaveBeenCalledWith(
      'SELECT region, SUM(revenue) AS total FROM orders GROUP BY 1',
    );
  });

  it('switches providers and never persists BYOK api_key to localStorage', () => {
    render(<Harness onApplySql={vi.fn()} />);

    fireEvent.click(screen.getByRole('button', { name: /AI provider settings/i }));
    fireEvent.click(screen.getByRole('button', { name: 'BYOK' }));

    const keyInput = screen.getByPlaceholderText('sk-...');
    fireEvent.change(keyInput, { target: { value: 'sk-secret-key' } });

    const stored = window.localStorage.getItem('ducklens.ai.config') ?? '';
    expect(stored).toContain('"provider":"byok"');
    expect(stored).not.toContain('sk-secret-key');
  });

  it('invokes fix-sql endpoint and displays suggested SQL fix', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({
        reply: 'Use `amount` instead of `amnt`.',
        explanation: 'Use `amount` instead of `amnt`.',
        suggested_sql: 'SELECT amount FROM sales',
        provider: 'ollama',
        model: 'llama3.1',
      }),
    });
    vi.stubGlobal('fetch', fetchMock);

    render(
      <Harness
        onApplySql={vi.fn()}
        initialFixError={{ sql: 'SELECT amnt FROM sales', error: 'column amnt not found' }}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Trigger Fix' }));

    await waitFor(() => {
      expect(screen.getByText('SELECT amount FROM sales')).toBeTruthy();
    });
    expect(fetchMock).toHaveBeenCalledWith(
      '/workspaces/7/ai/fix-sql',
      expect.objectContaining({ method: 'POST' }),
    );
  });
});
