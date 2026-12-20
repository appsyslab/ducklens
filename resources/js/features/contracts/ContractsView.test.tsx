import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import ContractsView from './ContractsView';
import type { ContractsController } from './useContracts';

function makeController(overrides: Partial<ContractsController> = {}): ContractsController {
  return {
    contracts: [],
    activeContract: null,
    name: 'orders-daily',
    setName: vi.fn(),
    yamlSpec: 'apiVersion: v3.0.1\nkind: DataContract\nname: orders-daily',
    setYamlSpec: vi.fn(),
    targetJson: '{"kind":"source","name":"orders"}',
    setTargetJson: vi.fn(),
    runResult: null,
    runs: [],
    saving: false,
    running: false,
    generating: false,
    error: null,
    setError: vi.fn(),
    generateFromSummary: vi.fn().mockResolvedValue(true),
    saveContract: vi.fn().mockResolvedValue(null),
    runContract: vi.fn().mockResolvedValue(undefined),
    loadContract: vi.fn(),
    newContract: vi.fn(),
    deleteContract: vi.fn().mockResolvedValue(undefined),
    fetchRuns: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

describe('ContractsView', () => {
  it('renders empty guidance before first run', () => {
    render(<ContractsView contracts={makeController()} />);
    expect(screen.getByDisplayValue('orders-daily')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Run Checks/i })).toBeTruthy();
    expect(screen.getByText(/ODCS v3 Contract YAML/i)).toBeTruthy();
  });

  it('renders check results and drift summary', () => {
    const controller = makeController({
      runResult: {
        passed: false,
        error_count: 1,
        warn_count: 1,
        row_count: 42,
        schema_changes: [
          { column: 'legacy', change_type: 'removed', left_type: 'VARCHAR' },
        ],
        checks: [
          {
            name: 'schema.legacy.exists',
            column: 'legacy',
            check_type: 'schema_drift',
            severity: 'error',
            passed: false,
            message: 'Column "legacy" is missing from target',
          },
          {
            name: 'warn_small_rows',
            check_type: 'quality_sql',
            severity: 'warn',
            passed: false,
            message: 'Quality rule returned 1 failing row(s)',
          },
        ],
        drift_summary: 'schema drift (1 missing); 1 error(s); 1 warning(s)',
        duration_ms: 12,
      },
    });
    render(<ContractsView contracts={controller} />);
    expect(screen.getByText('schema drift (1 missing); 1 error(s); 1 warning(s)')).toBeTruthy();
    expect(screen.getByText('schema.legacy.exists')).toBeTruthy();
    expect(screen.getByText('warn_small_rows')).toBeTruthy();
  });
});
