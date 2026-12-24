import { Loader2, Sparkles, UploadCloud } from 'lucide-react';
import { SUPPORTED_DROP_FORMAT_LABELS } from './fileDropUtils';

export interface FileDropOverlayProps {
  isDragging: boolean;
  uploading: boolean;
  statusMessage: string | null;
  autoSummarize: boolean;
  onAutoSummarizeChange: (enabled: boolean) => void;
}

export default function FileDropOverlay({
  isDragging,
  uploading,
  statusMessage,
  autoSummarize,
  onAutoSummarizeChange,
}: FileDropOverlayProps) {
  if (!isDragging && !uploading) return null;

  if (!isDragging && uploading) {
    return (
      <div
        role="status"
        aria-live="polite"
        className="fixed bottom-5 right-5 z-50 flex items-center gap-2.5 rounded-2xl border border-cyan-500/40 bg-white/95 dark:bg-slate-950/95 px-4 py-2.5 text-xs font-medium text-slate-800 dark:text-cyan-100 shadow-2xl backdrop-blur-md"
      >
        <Loader2 className="h-4 w-4 animate-spin text-cyan-500" />
        <span>{statusMessage ?? 'Uploading dropped file...'}</span>
      </div>
    );
  }

  return (
    <div
      data-testid="file-drop-overlay"
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 backdrop-blur-sm p-6 pointer-events-none"
    >
      <div className="pointer-events-auto flex w-full max-w-lg flex-col items-center rounded-3xl border-2 border-dashed border-cyan-400 bg-white/95 dark:bg-slate-950/95 px-8 py-10 text-center shadow-2xl">
        <div className="mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-cyan-500/15 text-cyan-500">
          <UploadCloud className="h-7 w-7" />
        </div>
        <h2 className="text-lg font-semibold text-slate-900 dark:text-white">
          Drop to Register &amp; Preview
        </h2>
        <p className="mt-1.5 text-xs text-slate-500 dark:text-slate-400">
          Instantly registers the source and runs a{' '}
          <span className="font-mono font-semibold text-cyan-600 dark:text-cyan-300">
            LIMIT 1000
          </span>{' '}
          preview (attaches tables for DuckDB / SQLite).
        </p>

        <div className="mt-4 flex flex-wrap items-center justify-center gap-1.5">
          {SUPPORTED_DROP_FORMAT_LABELS.map((ext) => (
            <span
              key={ext}
              className="rounded-lg border border-slate-200 dark:border-white/10 bg-slate-100 dark:bg-white/[0.06] px-2 py-0.5 font-mono text-[11px] font-medium text-slate-700 dark:text-slate-200"
            >
              {ext}
            </span>
          ))}
        </div>

        <label className="mt-5 inline-flex items-center gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs font-medium text-amber-700 dark:text-amber-300 cursor-pointer">
          <input
            type="checkbox"
            checked={autoSummarize}
            onChange={(e) => onAutoSummarizeChange(e.target.checked)}
            className="h-3.5 w-3.5 rounded accent-amber-500"
          />
          <Sparkles className="h-3.5 w-3.5" />
          Also run SUMMARIZE after drop
        </label>
      </div>
    </div>
  );
}
