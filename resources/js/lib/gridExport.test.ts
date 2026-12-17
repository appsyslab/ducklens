import { describe, expect, it } from 'vitest';
import {
  formatAsMarkdownTable,
  formatAsSqlInList,
  stringifyCellValue,
  type VisibleColumnEntry,
} from './gridExport';

describe('gridExport', () => {
  describe('stringifyCellValue', () => {
    it('stringifies primitives, nulls, and objects', () => {
      expect(stringifyCellValue(null)).toBe('NULL');
      expect(stringifyCellValue(undefined)).toBe('NULL');
      expect(stringifyCellValue('hello')).toBe('hello');
      expect(stringifyCellValue(42)).toBe('42');
      expect(stringifyCellValue(false)).toBe('false');
      expect(stringifyCellValue({ a: 1 })).toBe('{"a":1}');
    });
  });

  describe('formatAsMarkdownTable', () => {
    const cols: VisibleColumnEntry[] = [
      { col: { name: 'id', type: 'INTEGER' }, idx: 0 },
      { col: { name: 'note|raw', type: 'VARCHAR' }, idx: 1 },
    ];

    it('escapes pipes and newlines and renders Markdown table', () => {
      const res = formatAsMarkdownTable(cols, [
        [1, 'a|b\nc'],
        [2, null],
      ]);
      expect(res.capped).toBe(false);
      expect(res.exportedRows).toBe(2);
      expect(res.text).toBe(
        [
          '| id | note\\|raw |',
          '| --- | --- |',
          '| 1 | a\\|b<br>c |',
          '| 2 | NULL |',
        ].join('\n'),
      );
    });

    it('caps exported rows when exceeding maxRows', () => {
      const res = formatAsMarkdownTable(cols, [[1, 'a'], [2, 'b'], [3, 'c']], 2);
      expect(res.capped).toBe(true);
      expect(res.exportedRows).toBe(2);
      expect(res.totalRows).toBe(3);
    });

    it('returns empty text when no columns are visible', () => {
      expect(formatAsMarkdownTable([], [[1]]).text).toBe('');
    });
  });

  describe('formatAsSqlInList', () => {
    it('deduplicates values, omits NULLs, and escapes single quotes', () => {
      const rows = [["O'Brien"], ['Alice'], [null], ['Alice'], [undefined]];
      const res = formatAsSqlInList(0, rows, 'VARCHAR');
      expect(res.distinctCount).toBe(2);
      expect(res.nullCount).toBe(2);
      expect(res.text).toBe("IN ('O''Brien', 'Alice')");
    });

    it('formats numeric columns without quotes and multi-line when > 6 values', () => {
      const rows = [['1'], ['2'], ['3'], ['4'], ['5'], ['6'], ['7']];
      const res = formatAsSqlInList(0, rows, 'BIGINT');
      expect(res.distinctCount).toBe(7);
      expect(res.text).toBe('IN (\n  1,\n  2,\n  3,\n  4,\n  5,\n  6,\n  7\n)');
    });

    it('returns IS NULL when all rows are null and IN () when empty', () => {
      expect(formatAsSqlInList(0, [[null], [undefined]], 'VARCHAR').text).toBe('IS NULL');
      expect(formatAsSqlInList(0, [], 'VARCHAR').text).toBe('IN ()');
    });
  });
});
