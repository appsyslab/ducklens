import { Link, usePage } from '@inertiajs/react';
import { Aperture, ArrowRight, Code2, Moon, Sun } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import type { User } from '../types';

interface SiteLayoutProps {
  children: ReactNode;
  active: 'home' | 'features' | 'faq';
}

export default function SiteLayout({ children, active }: SiteLayoutProps) {
  const { props } = usePage<{ auth?: { user?: User }; registrationEnabled?: boolean }>();
  const user = props.auth?.user;
  const registrationEnabled = props.registrationEnabled !== false;
  const [dark, setDark] = useState(true);

  useEffect(() => {
    setDark(document.documentElement.classList.contains('dark'));
  }, []);

  function toggleTheme() {
    const next = !dark;
    setDark(next);
    document.documentElement.classList.toggle('dark', next);
    try {
      localStorage.setItem('duckdb-query-theme', next ? 'dark' : 'light');
    } catch {
      // ignore
    }
  }

  return (
    <div className="min-h-screen flex flex-col cyber-bg text-slate-900 dark:text-slate-100">
      {/* Floating Glass Header */}
      <header className="sticky top-0 z-40 border-b border-slate-200/80 dark:border-white/[0.08] glass-panel">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
          <Link href="/" className="flex items-center gap-2.5 group">
            <div className="h-9 w-9 rounded-xl bg-gradient-to-br from-cyan-400 via-sky-500 to-indigo-600 flex items-center justify-center text-slate-950 shadow-[0_0_24px_rgba(34,211,238,0.45)] group-hover:scale-105 transition">
              <Aperture className="h-5 w-5" />
            </div>
            <div className="flex items-center gap-2">
              <span className="font-display text-lg font-bold tracking-tight text-slate-900 dark:text-white">
                Duck<span className="text-cyan-600 dark:text-cyan-400">Lens</span>
              </span>
              <span className="hidden sm:inline-block rounded-full border border-cyan-500/30 bg-cyan-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-cyan-700 dark:text-cyan-300">
                OPEN SOURCE
              </span>
            </div>
          </Link>

          <nav className="hidden md:flex items-center gap-1 text-sm font-medium">
            {[
              { key: 'home', label: 'Overview', href: '/' },
              { key: 'features', label: 'Features', href: '/features' },
              { key: 'faq', label: 'FAQ', href: '/faq' },
            ].map((item) => (
              <Link
                key={item.key}
                href={item.href}
                className={`rounded-lg px-3.5 py-1.5 transition ${
                  active === item.key
                    ? 'bg-cyan-500/15 text-cyan-700 dark:text-cyan-300 font-semibold'
                    : 'text-slate-600 dark:text-slate-300 hover:bg-slate-200/60 dark:hover:bg-white/[0.06] hover:text-slate-900 dark:hover:text-white'
                }`}
              >
                {item.label}
              </Link>
            ))}
          </nav>

          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={toggleTheme}
              title="Toggle theme"
              className="rounded-xl border border-slate-300/80 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] p-2 text-slate-600 dark:text-slate-300 hover:bg-white dark:hover:bg-white/[0.08] cursor-pointer"
            >
              {dark ? <Sun className="h-4 w-4 text-amber-400" /> : <Moon className="h-4 w-4 text-indigo-600" />}
            </button>

            {user ? (
              <Link
                href="/workbench"
                className="inline-flex items-center gap-1.5 rounded-xl neon-cyan-btn px-4 py-2 text-xs font-semibold text-slate-950 transition"
              >
                Open Workbench
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            ) : (
              <>
                <Link
                  href="/login"
                  className={`${registrationEnabled ? 'hidden sm:inline-flex' : 'inline-flex'} items-center rounded-xl border border-slate-300/80 dark:border-white/15 bg-white/60 dark:bg-white/[0.04] hover:bg-white dark:hover:bg-white/[0.08] px-3.5 py-2 text-xs font-semibold text-slate-700 dark:text-slate-200 transition`}
                >
                  Sign In
                </Link>
                {registrationEnabled && (
                  <Link
                    href="/register"
                    className="inline-flex items-center gap-1.5 rounded-xl neon-cyan-btn px-4 py-2 text-xs font-semibold text-slate-950 transition"
                  >
                    Get Started
                    <ArrowRight className="h-3.5 w-3.5" />
                  </Link>
                )}
              </>
            )}
          </div>
        </div>
      </header>

      {/* Page Body */}
      <main className="flex-1">{children}</main>

      {/* Open Source Footer */}
      <footer className="border-t border-slate-200/80 dark:border-white/[0.08] glass-panel mt-20">
        <div className="mx-auto max-w-6xl px-4 sm:px-6 py-12">
          <div className="grid grid-cols-1 md:grid-cols-4 gap-8">
            <div className="md:col-span-2 space-y-3">
              <div className="flex items-center gap-2.5">
                <div className="h-8 w-8 rounded-xl bg-gradient-to-br from-cyan-400 via-sky-500 to-indigo-600 flex items-center justify-center text-slate-950">
                  <Aperture className="h-4 w-4" />
                </div>
                <span className="font-display text-base font-bold text-slate-900 dark:text-white">
                  Duck<span className="text-cyan-600 dark:text-cyan-400">Lens</span>
                </span>
              </div>
              <p className="text-xs leading-relaxed text-slate-600 dark:text-slate-400 max-w-sm">
                A simpler workspace for analysts to query Databricks, Amazon S3, and local files,
                write SQL and Python notebooks, and share charts—running privately on your own
                machines.
              </p>
              <div className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 font-mono text-[11px] text-emerald-700 dark:text-emerald-300">
                <Code2 className="h-3.5 w-3.5" />
                Free &amp; Open Source · MIT License
              </div>
            </div>

            <div>
              <h4 className="font-mono text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400 mb-3">
                Platform
              </h4>
              <ul className="space-y-2 text-xs text-slate-600 dark:text-slate-300">
                <li>
                  <Link href="/" className="hover:text-cyan-500 transition">
                    Overview
                  </Link>
                </li>
                <li>
                  <Link href="/features" className="hover:text-cyan-500 transition">
                    Features
                  </Link>
                </li>
                <li>
                  <Link href="/faq" className="hover:text-cyan-500 transition">
                    FAQ
                  </Link>
                </li>
                <li>
                  <Link href="/workbench" className="hover:text-cyan-500 transition">
                    Workbench
                  </Link>
                </li>
              </ul>
            </div>

            <div>
              <h4 className="font-mono text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400 mb-3">
                Built On
              </h4>
              <ul className="space-y-2 font-mono text-xs text-slate-500 dark:text-slate-400">
                <li>Fast Local DuckDB Engine</li>
                <li>Single-File Server</li>
                <li>Encrypted Passwords &amp; Keys</li>
                <li>Standard CSV, Parquet &amp; Notebooks</li>
              </ul>
            </div>
          </div>

          <div className="mt-10 flex flex-col sm:flex-row items-center justify-between gap-4 border-t border-slate-200/70 dark:border-white/[0.06] pt-6 text-xs text-slate-500 dark:text-slate-400">
            <p>© {new Date().getFullYear()} DuckLens Contributors. Released under the MIT License.</p>
            <p className="font-mono text-[11px]">Private by default · No tracking · Your data never leaves your network</p>
          </div>
        </div>
      </footer>
    </div>
  );
}
