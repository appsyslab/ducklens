import { describe, expect, it } from 'vitest';
import {
  clampQueryForInstantRun,
  hasExplicitLimit,
  isSafeInstantRunQuery,
  stripSqlCommentsAndStrings,
} from './instantRun';

describe('instantRun', () => {
  it('allows single read-only SELECT and WITH queries', () => {
    expect(isSafeInstantRunQuery('SELECT * FROM orders')).toBe(true);
    expect(isSafeInstantRunQuery('  -- preview\nSELECT id, total FROM orders;  ')).toBe(true);
    expect(
      isSafeInstantRunQuery('WITH recent AS (SELECT * FROM orders) SELECT * FROM recent LIMIT 50'),
    ).toBe(true);
    expect(isSafeInstantRunQuery("SELECT 'DROP TABLE orders' AS note FROM orders")).toBe(true);
  });

  it('rejects mutating, DDL, multi-statement, and non-SELECT/WITH queries', () => {
    expect(isSafeInstantRunQuery('')).toBe(false);
    expect(isSafeInstantRunQuery('-- just a comment')).toBe(false);
    expect(isSafeInstantRunQuery('DROP TABLE orders')).toBe(false);
    expect(isSafeInstantRunQuery('DELETE FROM orders WHERE id = 1')).toBe(false);
    expect(isSafeInstantRunQuery('CREATE TABLE x AS SELECT 1')).toBe(false);
    expect(isSafeInstantRunQuery('SELECT 1; SELECT 2')).toBe(false);
    expect(isSafeInstantRunQuery('SELECT 1; DROP TABLE orders')).toBe(false);
    expect(isSafeInstantRunQuery("ATTACH '/tmp/a.duckdb' AS a")).toBe(false);
    expect(isSafeInstantRunQuery('COPY orders TO "/tmp/out.csv"')).toBe(false);
    expect(isSafeInstantRunQuery('PRAGMA version')).toBe(false);
  });

  it('detects top-level LIMIT without being fooled by subqueries or strings', () => {
    expect(hasExplicitLimit('SELECT * FROM orders LIMIT 25')).toBe(true);
    expect(hasExplicitLimit('SELECT * FROM orders')).toBe(false);
    expect(hasExplicitLimit('SELECT * FROM (SELECT * FROM orders LIMIT 10) t')).toBe(false);
    expect(hasExplicitLimit("SELECT 'LIMIT 10' FROM orders")).toBe(false);
  });

  it('clamps unbounded queries and preserves explicit LIMIT clauses', () => {
    expect(clampQueryForInstantRun('SELECT * FROM orders')).toBe(
      'SELECT * FROM orders\nLIMIT 1000',
    );
    expect(clampQueryForInstantRun('SELECT * FROM orders;', 250)).toBe(
      'SELECT * FROM orders\nLIMIT 250',
    );
    expect(clampQueryForInstantRun('SELECT * FROM orders LIMIT 15;')).toBe(
      'SELECT * FROM orders LIMIT 15',
    );
    expect(clampQueryForInstantRun('SELECT * FROM orders', 50000)).toBe(
      'SELECT * FROM orders\nLIMIT 1000',
    );
  });

  it('strips comments and single-quoted strings cleanly', () => {
    expect(stripSqlCommentsAndStrings("SELECT /* note */ 'it''s ok' -- end\nFROM t")).not.toContain(
      'note',
    );
  });
});
