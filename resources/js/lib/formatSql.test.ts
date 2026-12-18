import { describe, expect, it } from 'vitest';
import { formatDuckSQL } from './formatSql';

describe('formatDuckSQL', () => {
  it('uppercases clause keywords and places them on separate lines', () => {
    const input =
      'select region, count(*) from sales where amount > 10 group by region order by 2 desc limit 5';
    const lines = formatDuckSQL(input)
      .split('\n')
      .map((l) => l.trim());
    expect(lines).toEqual([
      'SELECT region, count(*)',
      'FROM sales',
      'WHERE amount > 10',
      'GROUP BY region',
      'ORDER BY 2 desc',
      'LIMIT 5',
    ]);
  });

  it('collapses extra whitespace and strips leading or duplicate blank lines', () => {
    const input =
      '  with   cte as (select 1)   select *   from cte  where a = 1  union all  select * from other  ';
    const formatted = formatDuckSQL(input);
    expect(formatted).toContain('WITH cte as (');
    expect(formatted).toContain('UNION ALL');
    expect(formatted.startsWith('\n')).toBe(false);
    expect(formatted).not.toContain('\n\n');
  });

  it('returns empty string for whitespace-only input', () => {
    expect(formatDuckSQL('   \n\t  ')).toBe('');
  });
});
