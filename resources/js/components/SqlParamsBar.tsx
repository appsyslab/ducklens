import { AlertTriangle, Code2, SlidersHorizontal } from 'lucide-react';
import { useMemo, useState } from 'react';
import {
  SQL_PARAM_TYPES,
  previewResolvedSql,
  type SqlParamType,
} from '../lib/sqlParams';
import type { QueryParam } from '../types';

interface SqlParamsBarProps {
  sql: string;
  params: QueryParam[];
  onChange: (next: QueryParam[]) => void;
  title?: string;
  showPreviewToggle?: boolean;
}

export default function SqlParamsBar({
  sql,
  params,
  onChange,
  title = 'Parameters',
  showPreviewToggle = true,
}: SqlParamsBarProps) {
  const [showPreview, setShowPreview] = useState(false);

  const preview = useMemo(() => previewResolvedSql(sql, params), [sql, params]);

  if (params.length === 0) return null;

  function updateParam(name: string, patch: Partial<QueryParam>) {
    onChange(params.map((p) => (p.name === name ? { ...p, ...patch } : p)));
  }

  return (
    <div className="border-b border-slate-200/80 dark:border-white/[0.08] bg-indigo-50/40 dark:bg-indigo-950/20 px-3 py-2 space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5">
          <SlidersHorizontal className="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
          <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-indigo-700 dark:text-indigo-300">
            {title} ({params.length})
          </span>
          {preview.missing.length > 0 && (
            <span className="inline-flex items-center gap-1 rounded-md bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-700 dark:text-amber-300">
              <AlertTriangle className="h-3 w-3" />
              Missing: {preview.missing.join(', ')}
            </span>
          )}
          {preview.error && (
            <span className="inline-flex items-center gap-1 rounded-md bg-rose-500/15 px-1.5 py-0.5 font-mono text-[10px] text-rose-700 dark:text-rose-300">
              <AlertTriangle className="h-3 w-3" />
              {preview.error}
            </span>
          )}
        </div>

        {showPreviewToggle && (
          <button
            type="button"
            onClick={() => setShowPreview((v) => !v)}
            className={`inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 font-mono text-[10px] font-medium transition cursor-pointer ${
              showPreview
                ? 'border-indigo-500/50 bg-indigo-500/20 text-indigo-700 dark:text-indigo-200'
                : 'border-slate-200 dark:border-white/10 bg-white/60 dark:bg-black/25 text-slate-600 dark:text-slate-300 hover:border-indigo-400'
            }`}
          >
            <Code2 className="h-3 w-3" />
            {showPreview ? 'Hide Resolved SQL' : 'Preview SQL'}
          </button>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {params.map((param) => (
          <div
            key={param.name}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200/90 dark:border-white/10 bg-white/80 dark:bg-black/35 px-2 py-1 text-[11px]"
          >
            <span className="font-mono text-[11px] font-semibold text-indigo-700 dark:text-indigo-300">
              {`{{${param.name}}}`}
            </span>

            <select
              aria-label={`Type for ${param.name}`}
              value={param.type}
              onChange={(e) =>
                updateParam(param.name, { type: e.target.value as SqlParamType })
              }
              className="rounded border border-slate-200 dark:border-white/10 bg-slate-50 dark:bg-slate-900 px-1 py-0.5 font-mono text-[10px] text-slate-700 dark:text-slate-300 focus:outline-none cursor-pointer"
            >
              {SQL_PARAM_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </select>

            {param.type === 'boolean' ? (
              <select
                aria-label={`Value for ${param.name}`}
                value={param.value}
                onChange={(e) => updateParam(param.name, { value: e.target.value })}
                className="w-24 rounded border border-slate-200 dark:border-white/10 bg-white dark:bg-black/40 px-1.5 py-0.5 font-mono text-[11px] text-slate-900 dark:text-white focus:border-indigo-400 focus:outline-none"
              >
                <option value="">
                  {param.default ? `default (${param.default})` : 'select...'}
                </option>
                <option value="true">true</option>
                <option value="false">false</option>
              </select>
            ) : (
              <input
                type={param.type === 'date' ? 'date' : 'text'}
                aria-label={`Value for ${param.name}`}
                value={param.value}
                onChange={(e) => updateParam(param.name, { value: e.target.value })}
                placeholder={
                  param.default ? `default: ${param.default}` : `Enter ${param.type}...`
                }
                className="w-32 rounded border border-slate-200 dark:border-white/10 bg-white dark:bg-black/40 px-2 py-0.5 font-mono text-[11px] text-slate-900 dark:text-white placeholder:text-slate-400 focus:border-indigo-400 focus:outline-none"
              />
            )}
          </div>
        ))}
      </div>

      {showPreview && (
        <pre className="max-h-24 overflow-auto rounded-lg border border-indigo-500/25 bg-slate-950/90 px-2.5 py-1.5 font-mono text-[11px] text-cyan-200 whitespace-pre-wrap">
          {preview.resolved}
        </pre>
      )}
    </div>
  );
}
