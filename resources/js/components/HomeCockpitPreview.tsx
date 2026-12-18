import { useState } from 'react';

export default function HomeCockpitPreview() {
  const [previewTab, setPreviewTab] = useState<'sql' | 'summarize' | 'notebook'>('sql');

  return (
    <div className="mt-14 rounded-3xl border border-slate-200/90 dark:border-cyan-500/25 glass-panel shadow-2xl overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/80 dark:border-white/10 bg-slate-100/70 dark:bg-black/40 px-4 py-2.5">
        <div className="flex items-center gap-2">
          <span className="h-2.5 w-2.5 rounded-full bg-rose-500/80" />
          <span className="h-2.5 w-2.5 rounded-full bg-amber-400/80" />
          <span className="h-2.5 w-2.5 rounded-full bg-emerald-400/80" />
          <span className="ml-2 font-mono text-[11px] text-slate-500 dark:text-slate-400">
            ducklens://workbench/q1-revenue
          </span>
        </div>

        <div className="flex items-center gap-1 rounded-xl border border-slate-200 dark:border-white/10 bg-white/70 dark:bg-black/40 p-0.5 text-xs">
          {[
            { key: 'sql', label: 'SQL + Results' },
            { key: 'summarize', label: 'SUMMARIZE Profile' },
            { key: 'notebook', label: 'Jupyter Notebook' },
          ].map((t) => (
            <button
              key={t.key}
              type="button"
              onClick={() => setPreviewTab(t.key as 'sql' | 'summarize' | 'notebook')}
              className={`rounded-lg px-3 py-1 font-mono text-[11px] font-semibold transition cursor-pointer ${
                previewTab === t.key
                  ? 'bg-cyan-500 text-slate-950'
                  : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-12 min-h-[300px]">
        {/* Mock Sidebar */}
        <div className="hidden md:flex md:col-span-3 flex-col border-r border-slate-200/70 dark:border-white/[0.07] bg-slate-50/60 dark:bg-black/20 p-4 space-y-4 font-mono text-[11px]">
          <div>
            <p className="text-[10px] uppercase tracking-widest text-cyan-500 mb-2">
              Datasets (3)
            </p>
            <div className="space-y-1.5 text-slate-700 dark:text-slate-300">
              <div className="rounded-lg border border-cyan-500/40 bg-cyan-500/10 px-2.5 py-1.5 flex justify-between">
                <span>demo_sales</span>
                <span className="text-[9px] text-cyan-400">CSV</span>
              </div>
              <div className="rounded-lg px-2.5 py-1.5 flex justify-between text-slate-500 dark:text-slate-400">
                <span>s3_events_2026</span>
                <span className="text-[9px]">PARQ</span>
              </div>
              <div className="rounded-lg px-2.5 py-1.5 flex justify-between text-slate-500 dark:text-slate-400">
                <span>archive_bundle</span>
                <span className="text-[9px]">ZIP</span>
              </div>
            </div>
          </div>
          <div>
            <p className="text-[10px] uppercase tracking-widest text-orange-400 mb-2">
              Unity Catalog
            </p>
            <div className="space-y-1 text-slate-500 dark:text-slate-400 pl-1">
              <div>▾ prod_uc.analytics</div>
              <div className="pl-3 text-cyan-500 dark:text-cyan-300">• daily_orders</div>
              <div className="pl-3">• customer_ltv</div>
            </div>
          </div>
        </div>

        {/* Mock Main Pane */}
        <div className="md:col-span-9 p-5 font-mono text-xs flex flex-col justify-between bg-white/40 dark:bg-transparent">
          {previewTab === 'sql' && (
            <div className="space-y-4">
              <div className="rounded-xl border border-slate-200 dark:border-white/10 bg-slate-950/95 p-4 text-cyan-100 leading-relaxed">
                <div>
                  <span className="text-cyan-400">SELECT</span> region,{' '}
                  <span className="text-amber-300">COUNT</span>(*) <span className="text-cyan-400">AS</span> orders,{' '}
                  <span className="text-amber-300">ROUND</span>(<span className="text-amber-300">SUM</span>(quantity * unit_price), 2) <span className="text-cyan-400">AS</span> revenue
                </div>
                <div>
                  <span className="text-cyan-400">FROM</span> <span className="text-emerald-300">&quot;prod_uc&quot;.&quot;analytics&quot;.&quot;daily_orders&quot;</span>
                </div>
                <div>
                  <span className="text-cyan-400">GROUP BY</span> region <span className="text-cyan-400">ORDER BY</span> revenue <span className="text-cyan-400">DESC</span>;
                </div>
              </div>

              <div className="overflow-hidden rounded-xl border border-slate-200 dark:border-white/10">
                <table className="w-full text-left text-[11px]">
                  <thead className="bg-slate-100 dark:bg-white/[0.04] text-slate-600 dark:text-slate-300">
                    <tr>
                      <th className="px-3 py-2">region</th>
                      <th className="px-3 py-2 text-right">orders</th>
                      <th className="px-3 py-2 text-right">revenue</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200/60 dark:divide-white/[0.06]">
                    {[
                      ['North America', '14,820', '$2,418,950.00'],
                      ['Europe', '9,412', '$1,682,110.40'],
                      ['Asia Pacific', '7,905', '$1,294,400.00'],
                    ].map(([r, o, rev]) => (
                      <tr key={r}>
                        <td className="px-3 py-2 text-slate-800 dark:text-slate-200">{r}</td>
                        <td className="px-3 py-2 text-right text-amber-600 dark:text-amber-300">{o}</td>
                        <td className="px-3 py-2 text-right text-cyan-600 dark:text-cyan-300">{rev}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {previewTab === 'summarize' && (
            <div className="space-y-3">
              <div className="flex items-center justify-between text-[11px] text-slate-500 dark:text-slate-400">
                <span className="text-cyan-500 font-semibold">SUMMARIZE telemetry · 14ms · 100% scan</span>
                <span>9 columns profiled</span>
              </div>
              {[
                { col: 'unit_price', type: 'DOUBLE', nullPct: 0, left: 18, width: 52, med: 44 },
                { col: 'quantity', type: 'BIGINT', nullPct: 0, left: 10, width: 38, med: 26 },
                { col: 'discount', type: 'DOUBLE', nullPct: 20, left: 5, width: 60, med: 32 },
              ].map((item) => (
                <div
                  key={item.col}
                  className="grid grid-cols-12 items-center gap-3 rounded-xl border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-black/30 px-3.5 py-2.5"
                >
                  <span className="col-span-3 font-semibold text-slate-900 dark:text-white">{item.col}</span>
                  <span className="col-span-2 text-cyan-600 dark:text-cyan-300 text-[10px]">{item.type}</span>
                  <div className="col-span-3 flex items-center gap-2">
                    <div className="h-1.5 flex-1 rounded-full bg-slate-200 dark:bg-white/10 overflow-hidden">
                      <div
                        className={`h-full rounded-full ${item.nullPct === 0 ? 'bg-emerald-400' : 'bg-amber-400'}`}
                        style={{ width: `${Math.max(item.nullPct, 6)}%` }}
                      />
                    </div>
                    <span className="text-[10px] text-slate-400">{item.nullPct}%</span>
                  </div>
                  <div className="col-span-4 relative h-3 flex items-center">
                    <div className="h-0.5 w-full bg-slate-300 dark:bg-white/15 rounded" />
                    <div
                      className="absolute h-2.5 rounded-sm bg-cyan-500/35 border border-cyan-400"
                      style={{ left: `${item.left}%`, width: `${item.width}%` }}
                    />
                    <div
                      className="absolute h-3 w-0.5 bg-amber-400"
                      style={{ left: `${item.med}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>
          )}

          {previewTab === 'notebook' && (
            <div className="space-y-3">
              <div className="rounded-xl border border-slate-200 dark:border-white/10 border-l-4 border-l-cyan-400 bg-white/60 dark:bg-black/30 p-3">
                <div className="text-[10px] text-cyan-400 mb-1">[1] SQL · 6ms</div>
                <div className="text-slate-800 dark:text-cyan-50">
                  SELECT region, SUM(revenue) AS total FROM demo_sales GROUP BY region;
                </div>
              </div>
              <div className="rounded-xl border border-slate-200 dark:border-white/10 border-l-4 border-l-amber-400 bg-white/60 dark:bg-black/30 p-3 space-y-2">
                <div className="text-[10px] text-amber-400">[2] PYTHON (Stateful Kernel) · 9ms</div>
                <div className="text-slate-800 dark:text-amber-100">
                  top = max(last_sql_rows, key=lambda r: r[&quot;total&quot;])
                  <br />
                  print(f&quot;Top region: &#123;top[&apos;region&apos;]&#125; → $&#123;top[&apos;total&apos;]:,.2f&#125;&quot;)
                </div>
                <div className="rounded-lg bg-slate-950 px-3 py-2 text-emerald-300 text-[11px]">
                  Top region: North America → $2,418,950.00
                </div>
              </div>
            </div>
          )}

          <div className="mt-4 flex items-center justify-between border-t border-slate-200/70 dark:border-white/[0.06] pt-3 text-[10px] text-slate-400">
            <span>Runs on your own machine · No cloud compute bills</span>
            <span>Export anytime: CSV · JSON · Parquet · Notebooks</span>
          </div>
        </div>
      </div>
    </div>
  );
}
