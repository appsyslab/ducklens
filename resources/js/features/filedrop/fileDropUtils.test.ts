import { describe, expect, it } from 'vitest';
import {
  buildPreviewSQL,
  deriveAliasFromFileName,
  detectDroppedFormat,
  extractDroppedLocalPath,
  isAttachedDBFormat,
  shouldTriggerSummarize,
} from './fileDropUtils';

describe('fileDropUtils', () => {
  it('detects supported extensions case-insensitively', () => {
    expect(detectDroppedFormat('orders.parquet')).toBe('parquet');
    expect(detectDroppedFormat('SALES.CSV')).toBe('csv');
    expect(detectDroppedFormat('events.csv.gz')).toBe('csv');
    expect(detectDroppedFormat('metrics.tsv')).toBe('csv');
    expect(detectDroppedFormat('logs.json')).toBe('json');
    expect(detectDroppedFormat('stream.NDJSON')).toBe('json');
    expect(detectDroppedFormat('records.jsonl')).toBe('json');
    expect(detectDroppedFormat('archive.json.gz')).toBe('json');
    expect(detectDroppedFormat('report.xlsx')).toBe('xlsx');
    expect(detectDroppedFormat('warehouse.duckdb')).toBe('duckdb');
    expect(detectDroppedFormat('legacy.db')).toBe('duckdb');
    expect(detectDroppedFormat('app.sqlite')).toBe('sqlite');
    expect(detectDroppedFormat('app.sqlite3')).toBe('sqlite');
    expect(detectDroppedFormat('bundle.zip')).toBe('zip');
  });

  it('returns null for unsupported extensions', () => {
    expect(detectDroppedFormat('notes.txt')).toBeNull();
    expect(detectDroppedFormat('script.py')).toBeNull();
    expect(detectDroppedFormat('')).toBeNull();
  });

  it('identifies attached database formats', () => {
    expect(isAttachedDBFormat('duckdb')).toBe(true);
    expect(isAttachedDBFormat('sqlite')).toBe(true);
    expect(isAttachedDBFormat('parquet')).toBe(false);
    expect(isAttachedDBFormat('csv')).toBe(false);
  });

  it('derives clean SQL aliases and resolves collisions', () => {
    expect(deriveAliasFromFileName('Sales 2026-Q4.parquet')).toBe('sales_2026_q4');
    expect(deriveAliasFromFileName('2026_orders.csv')).toBe('t_2026_orders');
    expect(deriveAliasFromFileName('ws.duckdb')).toBe('ws_db');
    expect(deriveAliasFromFileName('data.csv.gz')).toBe('data');
    expect(deriveAliasFromFileName('orders.parquet', new Set(['orders']))).toBe('orders_2');
    expect(deriveAliasFromFileName('orders.parquet', new Set(['orders', 'orders_2']))).toBe(
      'orders_3',
    );
  });

  it('extracts optional local path from desktop-wrapped File objects', () => {
    const browserFile = new File(['a,b\n1,2'], 'sample.csv', { type: 'text/csv' });
    expect(extractDroppedLocalPath(browserFile)).toBeNull();

    const desktopFile = new File(['a,b\n1,2'], 'sample.csv', { type: 'text/csv' });
    Object.defineProperty(desktopFile, 'path', { value: '/tmp/sample.csv' });
    expect(extractDroppedLocalPath(desktopFile)).toBe('/tmp/sample.csv');
  });

  it('builds clamped preview SQL with escaped identifier', () => {
    expect(buildPreviewSQL('orders')).toBe('SELECT *\nFROM "orders"\nLIMIT 1000;');
    expect(buildPreviewSQL('orders', 5000)).toBe('SELECT *\nFROM "orders"\nLIMIT 1000;');
    expect(buildPreviewSQL('my"table', 250)).toBe('SELECT *\nFROM "my""table"\nLIMIT 250;');
  });

  it('triggers SUMMARIZE only when opted in and not an attached DB', () => {
    expect(shouldTriggerSummarize('parquet', true)).toBe(true);
    expect(shouldTriggerSummarize('csv', false)).toBe(false);
    expect(shouldTriggerSummarize('duckdb', true)).toBe(false);
    expect(shouldTriggerSummarize('sqlite', true)).toBe(false);
  });
});
