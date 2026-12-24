import {
  BarChart3,
  Bot,
  ChevronDown,
  ChevronRight,
  Loader2,
  Play,
  Send,
  Settings2,
  ShieldCheck,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react';
import { type FormEvent, useState } from 'react';
import ChartRenderer, { parseChartData } from '../../components/ChartRenderer';
import type { AIChartSpec, AIConfig } from '../../types';
import type { AiAnalystController } from './useAiAnalyst';

export interface AiAnalystDrawerProps {
  open: boolean;
  controller: AiAnalystController;
  onClose: () => void;
  onApplySql: (sql: string) => void;
  onRunSql?: (sql: string) => void;
}

function ToolCallTrace({ calls }: { calls: NonNullable<AiAnalystController['turns'][number]['toolCalls']> }) {
  const [expanded, setExpanded] = useState(false);
  if (calls.length === 0) return null;

  return (
    <div className="mt-2 rounded-lg border border-slate-200/80 dark:border-white/10 bg-slate-50/80 dark:bg-slate-900/50 text-[11px]">
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex w-full items-center gap-1.5 px-2.5 py-1.5 text-left font-mono text-slate-600 dark:text-slate-300 hover:bg-slate-100/80 dark:hover:bg-white/5 rounded-lg cursor-pointer"
      >
        {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        <span>{calls.length} tool call{calls.length === 1 ? '' : 's'}</span>
        <span className="truncate opacity-70">({calls.map((c) => c.name).join(', ')})</span>
      </button>
      {expanded && (
        <div className="space-y-1.5 border-t border-slate-200/80 dark:border-white/10 p-2">
          {calls.map((call, idx) => (
            <div key={call.id || `${call.name}-${idx}`} className="font-mono text-[10px]">
              <div className="font-semibold text-cyan-700 dark:text-cyan-300">{call.name}</div>
              {call.arguments && (
                <pre className="mt-0.5 overflow-x-auto rounded bg-slate-900/90 p-1.5 text-slate-200">
                  {call.arguments}
                </pre>
              )}
              {call.error ? (
                <div className="mt-0.5 text-rose-600 dark:text-rose-300">Error: {call.error}</div>
              ) : call.result_json ? (
                <pre className="mt-0.5 max-h-28 overflow-auto rounded bg-slate-200/70 dark:bg-slate-950/70 p-1.5 text-slate-700 dark:text-slate-300">
                  {call.result_json}
                </pre>
              ) : null}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function InlineChartPreview({ chart, onApplySql }: { chart: AIChartSpec; onApplySql: (sql: string) => void }) {
  const parsed = parseChartData(chart.data_json);
  return (
    <div className="mt-2 rounded-xl border border-cyan-500/30 bg-white/80 dark:bg-slate-950/70 p-2.5">
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-800 dark:text-slate-100">
          <BarChart3 className="h-3.5 w-3.5 text-cyan-500" />
          <span className="truncate">{chart.title}</span>
        </div>
        {chart.sql && (
          <button
            type="button"
            onClick={() => onApplySql(chart.sql ?? '')}
            className="rounded-md bg-cyan-500/15 px-2 py-0.5 text-[10px] font-medium text-cyan-700 dark:text-cyan-300 hover:bg-cyan-500/25 cursor-pointer"
          >
            Load SQL
          </button>
        )}
      </div>
      <div className="overflow-x-auto">
        <ChartRenderer idPrefix="ai-preview" chartType={chart.chart_type} data={parsed} compact />
      </div>
    </div>
  );
}

export default function AiAnalystDrawer({
  open,
  controller,
  onClose,
  onApplySql,
  onRunSql,
}: AiAnalystDrawerProps) {
  const [input, setInput] = useState('');
  const [showSettings, setShowSettings] = useState(false);

  if (!open) return null;

  const { config, setConfig, turns, loading, error, sendMessage, clearChat } = controller;

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!input.trim() || loading) return;
    const text = input;
    setInput('');
    void sendMessage(text);
  };

  return (
    <div
      className="fixed inset-y-0 right-0 z-40 flex w-full max-w-md flex-col border-l border-slate-200/80 dark:border-white/10 bg-white/95 dark:bg-slate-950/95 backdrop-blur-xl shadow-2xl"
      role="dialog"
      aria-label="AI Data Analyst"
    >
      <div className="flex items-center justify-between border-b border-slate-200/80 dark:border-white/10 px-4 py-3">
        <div className="flex items-center gap-2">
          <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-gradient-to-br from-cyan-400 to-indigo-600 text-slate-950">
            <Sparkles className="h-4 w-4" />
          </div>
          <div>
            <h2 className="text-sm font-semibold text-slate-900 dark:text-white">AI Analyst</h2>
            <p className="font-mono text-[10px] text-slate-500 dark:text-slate-400">
              {config.provider} · {config.model}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => setShowSettings((v) => !v)}
            title="AI provider settings"
            aria-label="AI provider settings"
            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-white/10 cursor-pointer"
          >
            <Settings2 className="h-4 w-4" />
          </button>
          <button
            type="button"
            onClick={clearChat}
            title="Clear chat"
            aria-label="Clear chat"
            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-white/10 cursor-pointer"
          >
            <Trash2 className="h-4 w-4" />
          </button>
          <button
            type="button"
            onClick={onClose}
            title="Close AI Analyst"
            aria-label="Close AI Analyst"
            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-white/10 cursor-pointer"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div className="flex items-center gap-1.5 border-b border-slate-200/80 dark:border-white/10 bg-emerald-500/5 px-4 py-1.5 text-[11px] text-emerald-700 dark:text-emerald-300">
        <ShieldCheck className="h-3.5 w-3.5 shrink-0" />
        <span>
          {config.provider === 'byok'
            ? config.allow_row_data
              ? 'BYOK active · bounded row data enabled'
              : 'BYOK active · schema only (row data withheld)'
            : 'Local loopback only · zero external egress'}
        </span>
      </div>

      {showSettings && (
        <div className="space-y-2.5 border-b border-slate-200/80 dark:border-white/10 bg-slate-50/80 dark:bg-slate-900/60 px-4 py-3 text-xs">
          <div className="grid grid-cols-3 gap-1.5">
            {(['ollama', 'llamacpp', 'byok'] as AIConfig['provider'][]).map((prov) => (
              <button
                key={prov}
                type="button"
                onClick={() => setConfig({ provider: prov })}
                className={`rounded-lg border px-2 py-1 font-mono text-[11px] cursor-pointer transition ${
                  config.provider === prov
                    ? 'border-cyan-500 bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 font-semibold'
                    : 'border-slate-300 dark:border-white/10 text-slate-600 dark:text-slate-300'
                }`}
              >
                {prov === 'llamacpp' ? 'llama.cpp' : prov === 'byok' ? 'BYOK' : 'Ollama'}
              </button>
            ))}
          </div>
          <label className="block">
            <span className="text-[10px] font-medium uppercase tracking-wide text-slate-500">Base URL</span>
            <input
              type="text"
              value={config.base_url ?? ''}
              onChange={(e) => setConfig({ base_url: e.target.value })}
              className="mt-0.5 w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-[11px]"
              placeholder="http://127.0.0.1:11434/v1"
            />
          </label>
          <label className="block">
            <span className="text-[10px] font-medium uppercase tracking-wide text-slate-500">Model</span>
            <input
              type="text"
              value={config.model ?? ''}
              onChange={(e) => setConfig({ model: e.target.value })}
              className="mt-0.5 w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-[11px]"
              placeholder="llama3.1"
            />
          </label>
          {config.provider === 'byok' && (
            <label className="block">
              <span className="text-[10px] font-medium uppercase tracking-wide text-slate-500">
                API Key (memory only)
              </span>
              <input
                type="password"
                value={config.api_key ?? ''}
                onChange={(e) => setConfig({ api_key: e.target.value })}
                className="mt-0.5 w-full rounded-lg border border-slate-300 dark:border-white/10 bg-white dark:bg-slate-950 px-2.5 py-1.5 font-mono text-[11px]"
                placeholder="sk-..."
              />
            </label>
          )}
          <label className="flex items-center gap-2 text-[11px] text-slate-600 dark:text-slate-300 cursor-pointer">
            <input
              type="checkbox"
              checked={Boolean(config.allow_row_data)}
              onChange={(e) => setConfig({ allow_row_data: e.target.checked })}
            />
            <span>Allow bounded row samples in tool results (opt-in)</span>
          </label>
        </div>
      )}

      <div className="flex-1 overflow-y-auto px-4 py-3 space-y-3">
        {turns.length === 0 && (
          <div className="rounded-xl border border-dashed border-slate-300 dark:border-white/15 p-4 text-center text-xs text-slate-500 dark:text-slate-400">
            <Bot className="mx-auto mb-2 h-6 w-6 text-cyan-500/70" />
            <p className="font-medium text-slate-700 dark:text-slate-200">
              Ask about your sources, write DuckDB SQL, or generate a chart.
            </p>
            <p className="mt-1 text-[11px]">
              Disabled until you send a message. Uses your local Ollama / llama.cpp or BYOK endpoint.
            </p>
          </div>
        )}

        {turns.map((turn) => (
          <div
            key={turn.id}
            className={`rounded-xl px-3 py-2 text-xs leading-relaxed ${
              turn.role === 'user'
                ? 'ml-8 bg-cyan-500/15 text-slate-900 dark:text-cyan-100 border border-cyan-500/25'
                : 'mr-2 bg-slate-100/90 dark:bg-white/[0.05] text-slate-800 dark:text-slate-200 border border-slate-200/80 dark:border-white/10'
            }`}
          >
            <div className="whitespace-pre-wrap">{turn.content}</div>
            {turn.toolCalls && turn.toolCalls.length > 0 && <ToolCallTrace calls={turn.toolCalls} />}
            {turn.suggestedSql && (
              <div className="mt-2 rounded-lg border border-indigo-500/30 bg-slate-950 p-2">
                <pre className="overflow-x-auto font-mono text-[11px] text-cyan-200">
                  {turn.suggestedSql}
                </pre>
                <div className="mt-1.5 flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => onApplySql(turn.suggestedSql ?? '')}
                    className="rounded-md bg-cyan-500/20 hover:bg-cyan-500/30 px-2 py-0.5 text-[11px] font-medium text-cyan-300 cursor-pointer"
                  >
                    Apply SQL
                  </button>
                  {onRunSql && (
                    <button
                      type="button"
                      onClick={() => {
                        onApplySql(turn.suggestedSql ?? '');
                        onRunSql(turn.suggestedSql ?? '');
                      }}
                      className="inline-flex items-center gap-1 rounded-md bg-emerald-500/20 hover:bg-emerald-500/30 px-2 py-0.5 text-[11px] font-medium text-emerald-300 cursor-pointer"
                    >
                      <Play className="h-2.5 w-2.5" />
                      Apply & Run
                    </button>
                  )}
                </div>
              </div>
            )}
            {turn.chart && <InlineChartPreview chart={turn.chart} onApplySql={onApplySql} />}
          </div>
        ))}

        {loading && (
          <div className="flex items-center gap-2 text-xs text-slate-500 dark:text-slate-400">
            <Loader2 className="h-3.5 w-3.5 animate-spin text-cyan-500" />
            Thinking…
          </div>
        )}

        {error && (
          <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 font-mono text-[11px] text-rose-700 dark:text-rose-200">
            {error}
          </div>
        )}
      </div>

      <form onSubmit={handleSubmit} className="border-t border-slate-200/80 dark:border-white/10 p-3">
        <div className="flex items-end gap-2">
          <textarea
            rows={2}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                if (input.trim() && !loading) {
                  const text = input;
                  setInput('');
                  void sendMessage(text);
                }
              }
            }}
            placeholder="Ask about your tables or request a chart…"
            className="flex-1 resize-none rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-slate-900 px-3 py-2 text-xs text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
          />
          <button
            type="submit"
            disabled={loading || !input.trim()}
            aria-label="Send message"
            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-cyan-500 text-slate-950 hover:bg-cyan-400 disabled:opacity-40 cursor-pointer transition"
          >
            <Send className="h-4 w-4" />
          </button>
        </div>
      </form>
    </div>
  );
}
