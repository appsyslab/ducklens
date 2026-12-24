import { Link } from '@inertiajs/react';
import {
  Activity,
  ChevronDown,
  Cloud,
  Cpu,
  FolderKanban,
  Layers,
  LogOut,
  Moon,
  Sparkles,
  Sun,
} from 'lucide-react';
import { memo } from 'react';
import type { CloudContext, User, Workspace } from '../../types';

export interface WorkbenchHeaderProps {
  activeWorkspace: Workspace;
  ucConnectionCount: number;
  s3ProfileCount: number;
  dark: boolean;
  user?: User;
  cloud?: CloudContext;
  onOpenWorkspaces: () => void;
  onOpenUC: () => void;
  onOpenS3: () => void;
  onOpenAI?: () => void;
  onToggleTheme: () => void;
  onLogout: () => void;
}

function WorkbenchHeader({
  activeWorkspace,
  ucConnectionCount,
  s3ProfileCount,
  dark,
  user,
  cloud,
  onOpenWorkspaces,
  onOpenUC,
  onOpenS3,
  onOpenAI,
  onToggleTheme,
  onLogout,
}: WorkbenchHeaderProps) {
  return (
    <header className="flex h-13 shrink-0 items-center justify-between border-b border-slate-200/80 dark:border-white/[0.08] glass-panel px-4 z-20">
      <div className="flex items-center gap-3">
        <Link
          href="/"
          className="flex items-center gap-2.5 group"
          title="Back to DuckLens Home"
        >
          <div className="h-8 w-8 rounded-xl bg-gradient-to-br from-cyan-400 via-sky-500 to-indigo-600 flex items-center justify-center text-slate-950 shadow-[0_0_20px_rgba(34,211,238,0.4)] group-hover:scale-105 transition">
            <Cpu className="h-4.5 w-4.5" />
          </div>
          <span className="font-display text-sm font-bold tracking-tight text-slate-900 dark:text-white">
            Duck<span className="text-cyan-600 dark:text-cyan-400">Lens</span>
          </span>
        </Link>
        <div className="flex items-center gap-2.5">
          <span className="text-slate-300 dark:text-white/15">/</span>

          <button
            type="button"
            onClick={onOpenWorkspaces}
            className="inline-flex items-center gap-1.5 rounded-xl border border-indigo-500/35 bg-indigo-500/10 hover:bg-indigo-500/20 px-2.5 py-1 text-xs font-semibold text-indigo-700 dark:text-indigo-200 transition cursor-pointer"
          >
            <FolderKanban className="h-3.5 w-3.5 text-indigo-500 dark:text-indigo-400" />
            <span className="max-w-[160px] truncate">{activeWorkspace.name}</span>
            <ChevronDown className="h-3 w-3 opacity-70" />
          </button>

          <span className="hidden lg:inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 font-mono text-[10px] font-medium text-emerald-600 dark:text-emerald-300">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-400 animate-pulse" />
            ENGINE ONLINE
          </span>
        </div>
      </div>

      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={onOpenUC}
          className="inline-flex items-center gap-1.5 rounded-xl border border-orange-500/30 bg-orange-500/10 hover:bg-orange-500/20 px-3 py-1.5 text-xs font-medium text-orange-700 dark:text-orange-300 transition cursor-pointer"
        >
          <Layers className="h-3.5 w-3.5 text-orange-500 dark:text-orange-400" />
          Unity Catalog
          {ucConnectionCount > 0 && (
            <span className="rounded-full bg-orange-500/20 px-1.5 font-mono text-[10px]">
              {ucConnectionCount}
            </span>
          )}
        </button>

        <button
          type="button"
          onClick={onOpenS3}
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] hover:bg-white dark:hover:bg-white/[0.08] px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 transition cursor-pointer"
        >
          <Cloud className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
          S3 Secrets
          {s3ProfileCount > 0 && (
            <span className="rounded-full bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 px-1.5 font-mono text-[10px]">
              {s3ProfileCount}
            </span>
          )}
        </button>

        {onOpenAI && (
          <button
            type="button"
            onClick={onOpenAI}
            className="inline-flex items-center gap-1.5 rounded-xl border border-cyan-500/30 bg-cyan-500/10 hover:bg-cyan-500/20 px-3 py-1.5 text-xs font-medium text-cyan-700 dark:text-cyan-300 transition cursor-pointer"
          >
            <Sparkles className="h-3.5 w-3.5 text-cyan-500 dark:text-cyan-400" />
            <span className="hidden sm:inline">AI Analyst</span>
          </button>
        )}

        <Link
          href="/admin/observability"
          title="OpenTelemetry & Observability"
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] hover:bg-white dark:hover:bg-white/[0.08] px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 transition"
        >
          <Activity className="h-3.5 w-3.5 text-emerald-500 dark:text-emerald-400" />
          <span className="hidden sm:inline">Observability</span>
        </Link>

        <button
          type="button"
          onClick={onToggleTheme}
          title="Toggle theme"
          className="rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] p-1.5 text-slate-600 dark:text-slate-300 hover:bg-white dark:hover:bg-white/[0.08] cursor-pointer"
        >
          {dark ? (
            <Sun className="h-4 w-4 text-amber-400" />
          ) : (
            <Moon className="h-4 w-4 text-indigo-600" />
          )}
        </button>

        <div className="h-4 w-px bg-slate-300 dark:bg-white/10 mx-1" />

        {cloud && (
          <div className="hidden lg:flex items-center gap-1.5 mr-1">
            {cloud.org_name && (
              <span className="inline-flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-indigo-700 dark:text-indigo-300">
                {cloud.org_name}
                {cloud.plan && (
                  <span className="rounded bg-indigo-500/20 px-1 text-[9px] uppercase">
                    {cloud.plan}
                  </span>
                )}
              </span>
            )}
            {cloud.team_url && (
              <a
                href={cloud.team_url}
                className="rounded-lg px-2 py-1 text-xs font-medium text-slate-600 dark:text-slate-300 hover:bg-slate-200/70 dark:hover:bg-white/10 transition"
              >
                Team
              </a>
            )}
            {cloud.billing_url && (
              <a
                href={cloud.billing_url}
                className="rounded-lg px-2 py-1 text-xs font-medium text-slate-600 dark:text-slate-300 hover:bg-slate-200/70 dark:hover:bg-white/10 transition"
              >
                Billing
              </a>
            )}
          </div>
        )}

        <span className="text-xs font-medium text-slate-600 dark:text-slate-300 hidden md:inline">
          {user?.name ?? user?.email}
        </span>
        <button
          type="button"
          onClick={onLogout}
          title="Sign out"
          className="inline-flex items-center gap-1 rounded-xl px-2.5 py-1.5 text-xs text-slate-500 dark:text-slate-400 hover:bg-rose-500/10 hover:text-rose-500 dark:hover:text-rose-400 transition cursor-pointer"
        >
          <LogOut className="h-3.5 w-3.5" />
        </button>
      </div>
    </header>
  );
}

export default memo(WorkbenchHeader);
