export function formatDuckSQL(input: string): string {
  const keywords = [
    'SELECT',
    'FROM',
    'WHERE',
    'GROUP BY',
    'ORDER BY',
    'HAVING',
    'LIMIT',
    'OFFSET',
    'LEFT JOIN',
    'RIGHT JOIN',
    'INNER JOIN',
    'FULL JOIN',
    'JOIN',
    'UNION ALL',
    'UNION',
    'WITH',
  ];
  let out = input.trim().replace(/\s+/g, ' ');
  for (const kw of keywords) {
    const re = new RegExp(`\\b${kw}\\b`, 'gi');
    out = out.replace(re, `\n${kw}`);
  }
  return out.replace(/^\n+/, '').replace(/\n{2,}/g, '\n');
}
