import { Download, Package } from 'lucide-react';
import { useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type { PythonEnvStatus } from '../../types';

export interface PythonEnvCardProps {
  initialPythonEnv: PythonEnvStatus;
}

export default function PythonEnvCard({ initialPythonEnv }: PythonEnvCardProps) {
  const [pythonEnv, setPythonEnv] = useState<PythonEnvStatus>(initialPythonEnv);
  const [pkgInput, setPkgInput] = useState('');
  const [installingPkgs, setInstallingPkgs] = useState(false);
  const [pipOutput, setPipOutput] = useState<string | null>(null);
  const [pipError, setPipError] = useState<string | null>(null);

  async function installPackages(pkgs: string[]) {
    if (pkgs.length === 0) return;
    setInstallingPkgs(true);
    setPipError(null);
    setPipOutput(null);
    try {
      const res = await apiFetch<{
        installed?: boolean;
        output?: string;
        error?: string;
        python_env?: PythonEnvStatus;
      }>('/admin/python/install', {
        method: 'POST',
        body: JSON.stringify({ packages: pkgs }),
      });
      if (!res.ok) {
        setPipError(res.data?.error ?? 'Failed to install packages.');
        if (res.data?.output) setPipOutput(res.data.output);
        return;
      }
      if (res.data?.output) setPipOutput(res.data.output);
      if (res.data?.python_env) setPythonEnv(res.data.python_env);
      setPkgInput('');
    } finally {
      setInstallingPkgs(false);
    }
  }

  return (
    <div className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Package className="h-4 w-4 text-cyan-500" />
          <h3 className="font-display text-sm font-bold text-slate-900 dark:text-white">
            Python Notebook Environment &amp; Packages (PyPI / Nexus)
          </h3>
        </div>
        {pythonEnv.default_packages.length > 0 && (
          <button
            type="button"
            disabled={installingPkgs || !pythonEnv.enabled}
            onClick={() => void installPackages(pythonEnv.default_packages)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-500/40 bg-cyan-500/10 hover:bg-cyan-500/20 px-3 py-1.5 text-xs font-semibold text-cyan-700 dark:text-cyan-300 transition cursor-pointer disabled:opacity-50"
          >
            <Download className="h-3.5 w-3.5" />
            Install Default Set ({pythonEnv.default_packages.join(', ')})
          </button>
        )}
      </div>

      <dl className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
        <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
          <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">PYTHON BINARY</dt>
          <dd
            className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate"
            title={pythonEnv.python_bin}
          >
            {pythonEnv.python_bin || 'Not found'}
          </dd>
        </div>
        <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
          <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">
            PIP INDEX / NEXUS URL
          </dt>
          <dd
            className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate"
            title={pythonEnv.index_url || 'Default PyPI'}
          >
            {pythonEnv.index_url || 'Default PyPI (pypi.org)'}
          </dd>
        </div>
        <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
          <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">
            TRUSTED HOSTS / CERT
          </dt>
          <dd className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate">
            {pythonEnv.trusted_hosts.length > 0
              ? pythonEnv.trusted_hosts.join(', ')
              : pythonEnv.cert_path || 'System CA'}
          </dd>
        </div>
        <div className="border-b border-slate-200/60 dark:border-white/[0.06] pb-2">
          <dt className="font-mono text-[10px] text-slate-500 dark:text-slate-400">
            ALLOWED PACKAGES POLICY
          </dt>
          <dd
            className="mt-0.5 font-mono text-xs text-slate-800 dark:text-slate-200 truncate"
            title={pythonEnv.allowed_packages.join(', ') || 'Unrestricted'}
          >
            {pythonEnv.allowed_packages.length > 0
              ? pythonEnv.allowed_packages.join(', ')
              : 'Unrestricted (all PyPI specs)'}
          </dd>
        </div>
      </dl>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          const pkgs = pkgInput
            .replace(/,/g, ' ')
            .split(/\s+/)
            .map((s) => s.trim())
            .filter(Boolean);
          void installPackages(pkgs);
        }}
        className="flex flex-col sm:flex-row gap-2"
      >
        <input
          type="text"
          value={pkgInput}
          onChange={(e) => setPkgInput(e.target.value)}
          disabled={installingPkgs || !pythonEnv.enabled}
          placeholder="e.g. requests pandas>=2.0 duckdb"
          className="flex-1 rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 px-3.5 py-2 font-mono text-xs text-slate-900 dark:text-white placeholder:text-slate-400 focus:outline-none focus:border-cyan-400"
        />
        <button
          type="submit"
          disabled={installingPkgs || !pythonEnv.enabled || pkgInput.trim() === ''}
          className="inline-flex items-center justify-center gap-1.5 rounded-xl neon-cyan-btn px-4 py-2 text-xs font-semibold text-slate-950 transition cursor-pointer disabled:opacity-50"
        >
          <Download className="h-3.5 w-3.5" />
          {installingPkgs ? 'Installing...' : 'Install into Venv'}
        </button>
      </form>

      {pipError && (
        <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-700 dark:text-rose-300 font-mono">
          {pipError}
        </div>
      )}

      {pipOutput && (
        <pre className="max-h-40 overflow-auto rounded-xl border border-white/10 bg-slate-950 p-3 font-mono text-[11px] text-slate-200">
          {pipOutput}
        </pre>
      )}

      <div>
        <p className="font-mono text-[10px] uppercase tracking-wider text-slate-500 dark:text-slate-400 mb-2">
          Installed Packages ({pythonEnv.installed.length})
        </p>
        <div className="flex flex-wrap gap-1.5 max-h-28 overflow-auto">
          {pythonEnv.installed.map((p) => (
            <span
              key={p.name}
              className="rounded-lg border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] px-2 py-0.5 font-mono text-[11px] text-slate-700 dark:text-slate-300"
            >
              {p.name}
              <span className="text-slate-400">=={p.version}</span>
            </span>
          ))}
        </div>
      </div>
    </div>
  );
}
