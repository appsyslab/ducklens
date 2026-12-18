import { describe, expect, it } from 'vitest';
import {
  isDdlStatement,
  parseSqlParams,
  parseStoredParams,
  previewResolvedSql,
  syncParamsWithSql,
} from './sqlParams';

describe('sqlParams', () => {
  describe('parseSqlParams', () => {
    it('parses typed, untyped, and default placeholders in order and deduplicates', () => {
      const sql = `
        SELECT * FROM {{tbl|identifier:demo_sales}}
        WHERE region = {{region}}
          AND amount >= {{min_amt|number:100}}
          AND region != {{region}}
      `;
      const parsed = parseSqlParams(sql);
      expect(parsed).toEqual([
        {
          name: 'tbl',
          type: 'identifier',
          explicitType: true,
          defaultValue: 'demo_sales',
          hasDefault: true,
        },
        {
          name: 'region',
          type: 'string',
          explicitType: false,
          defaultValue: '',
          hasDefault: false,
        },
        {
          name: 'min_amt',
          type: 'number',
          explicitType: true,
          defaultValue: '100',
          hasDefault: true,
        },
      ]);
    });

    it('ignores placeholders inside single-quoted literals and SQL comments', () => {
      const sql = `
        -- {{in_line_comment}}
        /* {{in_block_comment}} /* nested {{nested_comment}} */ */
        SELECT '{{in_literal}}', 'it''s {{escaped_literal}}', {{real_param}}
      `;
      expect(parseSqlParams(sql).map((p) => p.name)).toEqual(['real_param']);
    });

    it('ignores invalid placeholder names or unknown types', () => {
      const sql = 'SELECT {{123bad}}, {{good|unknown}}, {{valid_1|boolean:true}}';
      expect(parseSqlParams(sql)).toEqual([
        {
          name: 'valid_1',
          type: 'boolean',
          explicitType: true,
          defaultValue: 'true',
          hasDefault: true,
        },
      ]);
    });
  });

  describe('syncParamsWithSql', () => {
    it('preserves existing values and inferred types while honoring explicit SQL types', () => {
      const sql = 'SELECT * FROM t WHERE a = {{a}} AND b = {{b|number:42}}';
      const synced = syncParamsWithSql(sql, [
        { name: 'a', type: 'date', value: '2026-01-15' },
        { name: 'b', type: 'string', value: '99' },
        { name: 'stale', type: 'string', value: 'gone' },
      ]);
      expect(synced).toEqual([
        { name: 'a', type: 'date', value: '2026-01-15', default: undefined },
        { name: 'b', type: 'number', value: '99', default: '42' },
      ]);
    });

    it('returns empty array when SQL has no placeholders', () => {
      expect(syncParamsWithSql('SELECT 1;', [{ name: 'x', type: 'string', value: '1' }])).toEqual(
        [],
      );
    });
  });

  describe('parseStoredParams', () => {
    it('parses valid JSON and safely falls back on invalid inputs', () => {
      expect(parseStoredParams(null)).toEqual([]);
      expect(parseStoredParams('not json')).toEqual([]);
      expect(parseStoredParams('{}')).toEqual([]);
      expect(
        parseStoredParams(
          JSON.stringify([
            { name: 'p1', type: 'number', value: '10', default: '5' },
            { name: 'p2', type: 'bogus', value: 123 },
            { missingName: true },
          ]),
        ),
      ).toEqual([
        { name: 'p1', type: 'number', value: '10', default: '5' },
        { name: 'p2', type: 'string', value: '', default: undefined },
      ]);
    });
  });

  describe('previewResolvedSql', () => {
    it('formats string, number, boolean, date, and identifier values safely', () => {
      const sql = `SELECT * FROM {{tbl|identifier}} WHERE name = {{name}} AND amt > {{amt|number}} AND active = {{flag|boolean}} AND dt >= {{dt|date}}`;
      const result = previewResolvedSql(sql, [
        { name: 'tbl', type: 'identifier', value: 'main.orders' },
        { name: 'name', type: 'string', value: "O'Brien" },
        { name: 'amt', type: 'number', value: '12.5' },
        { name: 'flag', type: 'boolean', value: 'true' },
        { name: 'dt', type: 'date', value: '2026-03-01' },
      ]);
      expect(result.missing).toEqual([]);
      expect(result.error).toBeNull();
      expect(result.resolved).toBe(
        `SELECT * FROM "main"."orders" WHERE name = 'O''Brien' AND amt > 12.5 AND active = TRUE AND dt >= '2026-03-01'`,
      );
    });

    it('reports missing params and validation errors', () => {
      const missingRes = previewResolvedSql('SELECT {{a}}, {{b|number}}', [
        { name: 'b', type: 'number', value: 'not-a-num' },
      ]);
      expect(missingRes.missing).toEqual(['a']);
      expect(missingRes.error).toContain('must be a valid number');
    });

    it('uses inline defaults when param value is empty', () => {
      const res = previewResolvedSql('SELECT * FROM {{t|identifier:demo_sales}} LIMIT {{n|number:10}}', []);
      expect(res.missing).toEqual([]);
      expect(res.error).toBeNull();
      expect(res.resolved).toBe('SELECT * FROM "demo_sales" LIMIT 10');
    });
  });

  describe('isDdlStatement', () => {
    it('detects CREATE/DROP/ALTER TABLE, VIEW, SCHEMA ignoring comments', () => {
      expect(isDdlStatement('CREATE OR REPLACE TABLE foo AS SELECT 1')).toBe(true);
      expect(isDdlStatement('  -- comment\nDROP VIEW main.v1;')).toBe(true);
      expect(isDdlStatement('CREATE TEMP TABLE t1 (id INT);')).toBe(true);
      expect(isDdlStatement('/* CREATE TABLE fake */ SELECT * FROM users;')).toBe(false);
    });
  });
});
