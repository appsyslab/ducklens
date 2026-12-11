import { ArrowDown, ArrowUp, Cpu, Flame, Gauge, Layers, Play } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import type { ProfileBottleneck, ProfileNode, QueryProfile } from '../types';

interface QueryProfilerViewProps {
  profile: QueryProfile | null;
  loading: boolean;
  canRunProfile: boolean;
  onRunProfile: () => void;
}

type SortKey = 'self_time_ms' | 'wall_time_ms' | 'pct_of_total' | 'cardinality';

interface LayoutNode {
  node: ProfileNode;
  x: number;
  y: number;
  width: number;
  height: number;
  parentId?: string;
}

interface LayoutEdge {
  fromX: number;
  fromY: number;
  toX: number;
  toY: number;
  key: string;
}

const NODE_W = 196;
const NODE_H = 74;
const H_GAP = 28;
const V_GAP = 42;
const PAD = 24;

function computeTreeLayout(root: ProfileNode): {
  nodes: LayoutNode[];
  edges: LayoutEdge[];
  width: number;
  height: number;
} {
  const subtreeWidths = new Map<string, number>();

  function measure(n: ProfileNode): number {
    const children = n.children ?? [];
    if (children.length === 0) {
      subtreeWidths.set(n.id, NODE_W);
      return NODE_W;
    }
    const total =
      children.reduce((acc, ch) => acc + measure(ch), 0) + H_GAP * (children.length - 1);
    const w = Math.max(NODE_W, total);
    subtreeWidths.set(n.id, w);
    return w;
  }

  const totalW = measure(root);
  const nodes: LayoutNode[] = [];
  const edges: LayoutEdge[] = [];
  let maxDepth = 0;

  function place(n: ProfileNode, left: number, depth: number, parent?: LayoutNode) {
    maxDepth = Math.max(maxDepth, depth);
    const subW = subtreeWidths.get(n.id) ?? NODE_W;
    const x = left + (subW - NODE_W) / 2;
    const y = PAD + depth * (NODE_H + V_GAP);
    const placed: LayoutNode = {
      node: n,
      x,
      y,
      width: NODE_W,
      height: NODE_H,
      parentId: parent?.node.id,
    };
    nodes.push(placed);

    if (parent) {
      edges.push({
        fromX: parent.x + NODE_W / 2,
        fromY: parent.y + NODE_H,
        toX: placed.x + NODE_W / 2,
        toY: placed.y,
        key: `${parent.node.id}->${placed.node.id}`,
      });
    }

    const children = n.children ?? [];
    if (children.length > 0) {
      const childrenTotalW =
        children.reduce((acc, ch) => acc + (subtreeWidths.get(ch.id) ?? NODE_W), 0) +
        H_GAP * (children.length - 1);
      let cursor = left + (subW - childrenTotalW) / 2;
      for (const ch of children) {
        const cw = subtreeWidths.get(ch.id) ?? NODE_W;
        place(ch, cursor, depth + 1, placed);
        cursor += cw + H_GAP;
      }
    }
  }

  place(root, PAD, 0);

  return {
    nodes,
    edges,
    width: Math.max(totalW + PAD * 2, 520),
    height: PAD * 2 + (maxDepth + 1) * NODE_H + maxDepth * V_GAP,
  };
}

function heatColors(pct: number): {
  stroke: string;
  fill: string;
  badgeBg: string;
  badgeText: string;
  label: string;
} {
  if (pct >= 40) {
    return {
      stroke: '#f43f5e',
      fill: 'rgba(244, 63, 94, 0.14)',
      badgeBg: 'bg-rose-500/20 text-rose-600 dark:text-rose-300 border-rose-500/35',
      badgeText: '#fb7185',
      label: 'Hotspot',
    };
  }
  if (pct >= 15) {
    return {
      stroke: '#f59e0b',
      fill: 'rgba(245, 158, 11, 0.14)',
      badgeBg: 'bg-amber-500/20 text-amber-700 dark:text-amber-300 border-amber-500/35',
      badgeText: '#fbbf24',
      label: 'Warm',
    };
  }
  if (pct >= 5) {
    return {
      stroke: '#06b6d4',
      fill: 'rgba(6, 182, 212, 0.12)',
      badgeBg: 'bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 border-cyan-500/30',
      badgeText: '#22d3ee',
      label: 'Active',
    };
  }
  return {
    stroke: '#64748b',
    fill: 'rgba(100, 116, 139, 0.10)',
    badgeBg: 'bg-slate-500/15 text-slate-600 dark:text-slate-300 border-slate-500/25',
    badgeText: '#94a3b8',
    label: 'Fast',
  };
}

function formatMs(ms: number): string {
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)}s`;
  if (ms >= 10) return `${ms.toFixed(1)}ms`;
  return `${ms.toFixed(2)}ms`;
}

function indexNodes(root: ProfileNode | null | undefined): Map<string, ProfileNode> {
  const map = new Map<string, ProfileNode>();
  if (!root) return map;
  const walk = (n: ProfileNode) => {
    map.set(n.id, n);
    for (const ch of n.children ?? []) {
      walk(ch);
    }
  };
  walk(root);
  return map;
}

export default function QueryProfilerView({
  profile,
  loading,
  canRunProfile,
  onRunProfile,
}: QueryProfilerViewProps) {
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [sortKey, setSortKey] = useState<SortKey>('self_time_ms');
  const [sortDesc, setSortDesc] = useState(true);

  const nodeIndex = useMemo(() => indexNodes(profile?.root), [profile]);

  useEffect(() => {
    if (!profile) {
      setSelectedId(null);
      return;
    }
    const topId = profile.bottlenecks[0]?.node_id ?? profile.root?.id ?? null;
    setSelectedId(topId);
  }, [profile]);

  const layout = useMemo(() => {
    if (!profile?.root) return null;
    return computeTreeLayout(profile.root);
  }, [profile]);

  const sortedBottlenecks = useMemo<ProfileBottleneck[]>(() => {
    const list = [...(profile?.bottlenecks ?? [])];
    list.sort((a, b) => {
      const diff = a[sortKey] - b[sortKey];
      return sortDesc ? -diff : diff;
    });
    return list;
  }, [profile, sortKey, sortDesc]);

  const selectedNode = selectedId ? nodeIndex.get(selectedId) ?? null : null;

  function toggleSort(key: SortKey) {
    if (sortKey === key) {
      setSortDesc((prev) => !prev);
    } else {
      setSortKey(key);
      setSortDesc(true);
    }
  }

  function renderSortIcon(key: SortKey) {
    if (sortKey !== key) return null;
    return sortDesc ? (
      <ArrowDown className="inline h-3 w-3 ml-0.5" />
    ) : (
      <ArrowUp className="inline h-3 w-3 ml-0.5" />
    );
  }

  return (
    <div className="flex h-full flex-col">
      {/* Top Profiler Header */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-white/[0.02] px-4 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-2">
            <div className="h-6 w-6 rounded-md bg-violet-500/15 border border-violet-500/30 flex items-center justify-center text-violet-500 dark:text-violet-300">
              <Gauge className="h-3.5 w-3.5" />
            </div>
            <span className="font-display font-semibold text-slate-900 dark:text-white">
              Query Execution Profile
            </span>
          </div>

          {profile && (
            <div className="flex flex-wrap items-center gap-2 font-mono text-[11px]">
              <span className="rounded-md border border-cyan-500/25 bg-cyan-500/10 px-2 py-0.5 text-cyan-700 dark:text-cyan-300">
                Total: {formatMs(profile.total_time_ms)}
              </span>
              <span className="rounded-md border border-slate-300/70 dark:border-white/10 bg-white/70 dark:bg-white/[0.04] px-2 py-0.5 text-slate-700 dark:text-slate-300">
                Operators: {profile.operator_count}
              </span>
              <span className="rounded-md border border-slate-300/70 dark:border-white/10 bg-white/70 dark:bg-white/[0.04] px-2 py-0.5 text-slate-700 dark:text-slate-300">
                Rows: {profile.total_rows.toLocaleString()}
              </span>
            </div>
          )}
        </div>

        <div className="flex items-center gap-3">
          {/* Heat legend */}
          <div className="hidden lg:flex items-center gap-2 text-[10px] font-mono text-slate-500 dark:text-slate-400">
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-rose-500" />
              &ge;40%
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-amber-500" />
              15–39%
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-cyan-500" />
              5–14%
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-slate-500" />
              &lt;5%
            </span>
          </div>

          <button
            type="button"
            onClick={onRunProfile}
            disabled={loading || !canRunProfile}
            title="Run the current SQL query with DuckDB profiling enabled"
            className="inline-flex items-center gap-1.5 rounded-lg bg-violet-500 hover:bg-violet-400 disabled:opacity-50 px-3 py-1 text-xs font-semibold text-white transition cursor-pointer"
          >
            <Play className="h-3 w-3 fill-current" />
            {loading ? 'Profiling...' : 'Run & Profile'}
          </button>
        </div>
      </div>

      {!profile || !layout ? (
        <div className="flex flex-1 flex-col items-center justify-center p-10 text-center">
          <div className="h-12 w-12 rounded-2xl border border-violet-500/25 bg-violet-500/10 flex items-center justify-center text-violet-500 dark:text-violet-300 mb-3">
            <Flame className="h-6 w-6" />
          </div>
          <p className="font-display text-sm font-semibold text-slate-700 dark:text-slate-200">
            No execution profile loaded
          </p>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400 max-w-sm">
            Turn on &ldquo;Run &amp; Profile&rdquo; in the SQL toolbar or click &ldquo;Run &amp; Profile&rdquo; above to inspect the DuckDB physical operator DAG and bottlenecks.
          </p>
        </div>
      ) : (
        <div className="flex flex-1 flex-col min-h-0 overflow-hidden">
          {/* Upper split: DAG canvas + Selected Node Inspector */}
          <div className="flex flex-1 min-h-0 border-b border-slate-200 dark:border-white/10">
            <div className="flex-1 overflow-auto bg-slate-50/50 dark:bg-[#070c18]/70 p-3">
              <svg
                width={layout.width}
                height={layout.height}
                className="mx-auto block select-none"
                role="img"
                aria-label="Query execution operator graph"
              >
                <defs>
                  <marker
                    id="prof-arrow"
                    viewBox="0 0 10 10"
                    refX="6"
                    refY="5"
                    markerWidth="6"
                    markerHeight="6"
                    orient="auto-start-reverse"
                  >
                    <path d="M 0 1 L 8 5 L 0 9 z" fill="rgba(148,163,184,0.55)" />
                  </marker>
                </defs>

                {layout.edges.map((edge) => {
                  const midY = (edge.fromY + edge.toY) / 2;
                  const d = `M ${edge.fromX} ${edge.fromY} C ${edge.fromX} ${midY}, ${edge.toX} ${midY}, ${edge.toX} ${edge.toY}`;
                  return (
                    <path
                      key={edge.key}
                      d={d}
                      fill="none"
                      stroke="rgba(148, 163, 184, 0.45)"
                      strokeWidth={1.6}
                      markerStart="url(#prof-arrow)"
                    />
                  );
                })}

                {layout.nodes.map((item) => {
                  const colors = heatColors(item.node.pct_of_total);
                  const isSelected = item.node.id === selectedId;
                  const label =
                    item.node.operator_name.length > 22
                      ? `${item.node.operator_name.slice(0, 21)}…`
                      : item.node.operator_name;

                  return (
                    <g
                      key={item.node.id}
                      transform={`translate(${item.x}, ${item.y})`}
                      onClick={() => setSelectedId(item.node.id)}
                      className="cursor-pointer"
                    >
                      <rect
                        width={item.width}
                        height={item.height}
                        rx={12}
                        fill={colors.fill}
                        stroke={isSelected ? '#38bdf8' : colors.stroke}
                        strokeWidth={isSelected ? 2.5 : 1.4}
                      />
                      {/* Top heat strip */}
                      <rect
                        x={1}
                        y={1}
                        width={Math.max(6, ((item.width - 2) * Math.min(100, item.node.pct_of_total)) / 100)}
                        height={4}
                        rx={2}
                        fill={colors.stroke}
                      />
                      <text
                        x={12}
                        y={25}
                        className="fill-slate-900 dark:fill-slate-100 font-mono text-[11px] font-semibold"
                      >
                        {label}
                      </text>
                      <text
                        x={12}
                        y={44}
                        className="fill-slate-600 dark:fill-slate-300 font-mono text-[10px]"
                      >
                        Self: {formatMs(item.node.self_time_ms)} ({item.node.pct_of_total.toFixed(1)}%)
                      </text>
                      <text
                        x={12}
                        y={60}
                        className="fill-slate-500 dark:fill-slate-400 font-mono text-[10px]"
                      >
                        Rows: {item.node.cardinality.toLocaleString()} · Wall: {formatMs(item.node.wall_time_ms)}
                      </text>
                    </g>
                  );
                })}
              </svg>
            </div>

            {/* Right Node Detail Inspector */}
            <aside className="w-72 shrink-0 overflow-auto border-l border-slate-200 dark:border-white/10 bg-white/70 dark:bg-white/[0.02] p-3 text-xs">
              <div className="flex items-center gap-1.5 mb-2.5">
                <Cpu className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
                <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
                  Operator Details
                </span>
              </div>

              {selectedNode ? (
                <div className="space-y-3">
                  <div>
                    <div className="font-mono text-xs font-semibold text-slate-900 dark:text-white break-all">
                      {selectedNode.operator_name}
                    </div>
                    {selectedNode.operator_type &&
                      selectedNode.operator_type !== selectedNode.operator_name && (
                        <div className="mt-0.5 font-mono text-[10px] text-slate-500 dark:text-slate-400">
                          {selectedNode.operator_type}
                        </div>
                      )}
                  </div>

                  <div className="grid grid-cols-2 gap-2">
                    <div className="rounded-lg border border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-black/30 p-2">
                      <div className="text-[10px] text-slate-500 dark:text-slate-400">Self Time</div>
                      <div className="font-mono text-xs font-semibold text-slate-900 dark:text-white">
                        {formatMs(selectedNode.self_time_ms)}
                      </div>
                    </div>
                    <div className="rounded-lg border border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-black/30 p-2">
                      <div className="text-[10px] text-slate-500 dark:text-slate-400">Share</div>
                      <div className="font-mono text-xs font-semibold text-cyan-600 dark:text-cyan-300">
                        {selectedNode.pct_of_total.toFixed(1)}%
                      </div>
                    </div>
                    <div className="rounded-lg border border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-black/30 p-2">
                      <div className="text-[10px] text-slate-500 dark:text-slate-400">Wall Time</div>
                      <div className="font-mono text-xs font-semibold text-slate-800 dark:text-slate-200">
                        {formatMs(selectedNode.wall_time_ms)}
                      </div>
                    </div>
                    <div className="rounded-lg border border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-black/30 p-2">
                      <div className="text-[10px] text-slate-500 dark:text-slate-400">Output Rows</div>
                      <div className="font-mono text-xs font-semibold text-slate-800 dark:text-slate-200">
                        {selectedNode.cardinality.toLocaleString()}
                      </div>
                    </div>
                  </div>

                  {typeof selectedNode.rows_scanned === 'number' && selectedNode.rows_scanned > 0 && (
                    <div className="rounded-lg border border-slate-200 dark:border-white/10 bg-slate-50/80 dark:bg-black/30 p-2 flex items-center justify-between">
                      <span className="text-[10px] text-slate-500 dark:text-slate-400">Rows Scanned</span>
                      <span className="font-mono text-xs font-semibold text-slate-800 dark:text-slate-200">
                        {selectedNode.rows_scanned.toLocaleString()}
                      </span>
                    </div>
                  )}

                  {selectedNode.extra_info && Object.keys(selectedNode.extra_info).length > 0 && (
                    <div className="space-y-1.5">
                      <div className="flex items-center gap-1 font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
                        <Layers className="h-3 w-3" />
                        Extra Info
                      </div>
                      <div className="space-y-1.5">
                        {Object.entries(selectedNode.extra_info).map(([k, v]) => (
                          <div
                            key={k}
                            className="rounded-lg border border-slate-200/80 dark:border-white/10 bg-slate-50/70 dark:bg-black/25 p-2"
                          >
                            <div className="font-mono text-[10px] font-semibold text-slate-600 dark:text-slate-300">
                              {k}
                            </div>
                            <div className="mt-0.5 font-mono text-[10px] text-slate-500 dark:text-slate-400 break-words whitespace-pre-wrap">
                              {v}
                            </div>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              ) : (
                <p className="text-slate-400">Click an operator node to inspect its details.</p>
              )}
            </aside>
          </div>

          {/* Lower Bottleneck Summary Table */}
          <div className="h-44 shrink-0 overflow-auto">
            <table className="w-full border-collapse text-left text-xs">
              <thead className="sticky top-0 z-10 bg-slate-100/95 dark:bg-[#0b1121]/95 border-b border-slate-200 dark:border-white/10">
                <tr>
                  <th className="px-3.5 py-2 font-semibold text-slate-700 dark:text-slate-300">
                    Operator
                  </th>
                  <th className="px-3.5 py-2 font-semibold text-slate-700 dark:text-slate-300 text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('self_time_ms')}
                      className="hover:text-cyan-500 cursor-pointer"
                    >
                      Self Time{renderSortIcon('self_time_ms')}
                    </button>
                  </th>
                  <th className="px-3.5 py-2 font-semibold text-slate-700 dark:text-slate-300 text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('pct_of_total')}
                      className="hover:text-cyan-500 cursor-pointer"
                    >
                      % Total{renderSortIcon('pct_of_total')}
                    </button>
                  </th>
                  <th className="px-3.5 py-2 font-semibold text-slate-700 dark:text-slate-300 text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('wall_time_ms')}
                      className="hover:text-cyan-500 cursor-pointer"
                    >
                      Wall Time{renderSortIcon('wall_time_ms')}
                    </button>
                  </th>
                  <th className="px-3.5 py-2 font-semibold text-slate-700 dark:text-slate-300 text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('cardinality')}
                      className="hover:text-cyan-500 cursor-pointer"
                    >
                      Rows{renderSortIcon('cardinality')}
                    </button>
                  </th>
                  <th className="px-3.5 py-2 font-semibold text-slate-700 dark:text-slate-300">
                    Details
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200/60 dark:divide-white/[0.05]">
                {sortedBottlenecks.map((row) => {
                  const isSelected = row.node_id === selectedId;
                  const colors = heatColors(row.pct_of_total);
                  return (
                    <tr
                      key={row.node_id}
                      onClick={() => setSelectedId(row.node_id)}
                      className={`cursor-pointer transition-colors ${
                        isSelected
                          ? 'bg-cyan-500/12 dark:bg-cyan-400/12'
                          : 'hover:bg-slate-100/80 dark:hover:bg-white/[0.04]'
                      }`}
                    >
                      <td className="px-3.5 py-1.5 font-mono font-semibold text-slate-900 dark:text-white whitespace-nowrap">
                        {row.operator_name}
                      </td>
                      <td className="px-3.5 py-1.5 font-mono tabular-nums text-right text-slate-800 dark:text-slate-200">
                        {formatMs(row.self_time_ms)}
                      </td>
                      <td className="px-3.5 py-1.5 text-right whitespace-nowrap">
                        <span
                          className={`inline-block rounded border px-1.5 py-0.5 font-mono text-[10px] font-semibold tabular-nums ${colors.badgeBg}`}
                        >
                          {row.pct_of_total.toFixed(1)}%
                        </span>
                      </td>
                      <td className="px-3.5 py-1.5 font-mono tabular-nums text-right text-slate-600 dark:text-slate-400">
                        {formatMs(row.wall_time_ms)}
                      </td>
                      <td className="px-3.5 py-1.5 font-mono tabular-nums text-right text-slate-700 dark:text-slate-300">
                        {row.cardinality.toLocaleString()}
                      </td>
                      <td
                        className="px-3.5 py-1.5 font-mono text-[11px] text-slate-500 dark:text-slate-400 max-w-[320px] truncate"
                        title={row.extra_summary}
                      >
                        {row.extra_summary || '—'}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
