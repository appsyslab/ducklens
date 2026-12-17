import { Head, Link, usePage } from '@inertiajs/react';
import {
  Activity,
  ArrowRight,
  BookOpen,
  Check,
  Code2,
  Copy,
  FileArchive,
  FolderKanban,
  Layers,
  LayoutDashboard,
  ShieldCheck,
  Sparkles,
  Terminal,
  Zap,
} from 'lucide-react';
import { useState } from 'react';
import HomeCockpitPreview from '../components/HomeCockpitPreview';
import SiteLayout from '../components/SiteLayout';
import type { User } from '../types';

const QUICKSTART_CMD = `npm install && npm run build
go build -o app . && ./app migrate --force
./app serve`;

export default function Home() {
  const { props } = usePage<{ auth?: { user?: User }; registrationEnabled?: boolean }>();
  const user = props.auth?.user;
  const registrationEnabled = props.registrationEnabled !== false;

  const [copied, setCopied] = useState(false);

  function copyQuickstart() {
    navigator.clipboard.writeText(QUICKSTART_CMD).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    });
  }

  return (
    <SiteLayout active="home">
      <Head title="A visual way to run notebooks and queries using duckdb against your data" />

      {/* Hero Section */}
      <section className="mx-auto max-w-6xl px-4 sm:px-6 pt-16 pb-12 sm:pt-24 sm:pb-16">
        <div className="text-center max-w-3xl mx-auto">
          <div className="inline-flex items-center gap-2 rounded-full border border-cyan-500/30 bg-cyan-500/10 px-3.5 py-1 font-mono text-[11px] font-semibold text-cyan-700 dark:text-cyan-300 mb-6">
            <span className="h-1.5 w-1.5 rounded-full bg-cyan-400 animate-pulse" />
            DATABRICKS · AMAZON S3 · LOCAL FILES · SQL &amp; PYTHON NOTEBOOKS
          </div>

          <h1 className="font-display text-4xl sm:text-6xl font-bold tracking-tight text-slate-900 dark:text-white leading-[1.08]">
            A visual way to run{' '}
            <span className="bg-gradient-to-r from-cyan-400 via-sky-400 to-amber-400 bg-clip-text text-transparent">
              notebooks and queries
            </span>{' '}
            using duckdb against your data.
          </h1>

          <p className="mt-5 text-base sm:text-lg text-slate-600 dark:text-slate-300 leading-relaxed max-w-2xl mx-auto">
            You can connect across multiple data backends. Turn fragmented local files, cloud object
            lakes, and Databricks Unity Catalog into board-ready answers—in milliseconds, inside your
            security perimeter, with zero data egress and zero per-seat tax.
          </p>

          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            <Link
              href={user ? '/workbench' : registrationEnabled ? '/register' : '/login'}
              className="inline-flex items-center gap-2 rounded-xl neon-cyan-btn px-6 py-3 text-sm font-semibold text-slate-950 transition"
            >
              {user ? 'Open Workbench' : registrationEnabled ? 'Start Your Workspace' : 'Sign In'}
              <ArrowRight className="h-4 w-4" />
            </Link>
            <Link
              href="/features"
              className="inline-flex items-center gap-2 rounded-xl border border-slate-300 dark:border-white/15 bg-white/70 dark:bg-white/[0.04] hover:bg-white dark:hover:bg-white/[0.08] px-6 py-3 text-sm font-semibold text-slate-800 dark:text-slate-200 transition"
            >
              See What It Can Do
            </Link>
          </div>
        </div>

        {/* Interactive Futuristic Cockpit Preview */}
        <HomeCockpitPreview />
      </section>

      {/* The Problem */}
      <section className="mx-auto max-w-6xl px-4 sm:px-6 pt-6 pb-8">
        <div className="rounded-3xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-8 sm:p-10 shadow-xl grid grid-cols-1 lg:grid-cols-12 gap-8 items-center">
          <div className="lg:col-span-5 space-y-3">
            <p className="font-mono text-xs font-semibold uppercase tracking-widest text-amber-600 dark:text-amber-400">
              The problem
            </p>
            <h2 className="font-display text-2xl sm:text-3xl font-bold text-slate-900 dark:text-white leading-tight">
              Analysts shouldn&apos;t have to choose between speed, cost, and governance.
            </h2>
          </div>
          <div className="lg:col-span-7 space-y-4 text-sm sm:text-base leading-relaxed text-slate-600 dark:text-slate-300">
            <p>
              Most analysis tools force a choice: pay for expensive cloud warehouses, upload data
              into browser tools that hit memory walls and security limits, or wrestle with
              notebooks that never quite connect to governed catalogs.
            </p>
            <p className="font-medium text-slate-900 dark:text-white">
              DuckLens removes the trade-off. It runs a high-speed local DuckDB engine on your
              machine or private server so you can query everything where it already lives.
            </p>
          </div>
        </div>
      </section>

      {/* Capability Bento Grid */}
      <section className="mx-auto max-w-6xl px-4 sm:px-6 py-16">
        <div className="text-center max-w-2xl mx-auto mb-12">
          <p className="font-mono text-xs font-semibold uppercase tracking-widest text-cyan-600 dark:text-cyan-400">
            Built for Analysts &amp; Data Teams
          </p>
          <h2 className="mt-2 font-display text-3xl sm:text-4xl font-bold text-slate-900 dark:text-white">
            Query Databricks, S3, and local files—without the extra setup
          </h2>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-5">
          {[
            {
              icon: FileArchive,
              accent: 'text-cyan-400 bg-cyan-500/15 border-cyan-500/30',
              title: 'All Your Files in One Place',
              desc: 'Open CSV and Parquet files from your computer, drop in ZIP folders, or browse Amazon S3 buckets directly—no waiting on engineering to load data first.',
            },
            {
              icon: Layers,
              accent: 'text-orange-400 bg-orange-500/15 border-orange-500/30',
              title: 'Works with Databricks',
              desc: 'Connect straight to your Databricks Unity Catalog tables and combine them with local reports or S3 files—without copying sensitive data around.',
            },
            {
              icon: Terminal,
              accent: 'text-sky-400 bg-sky-500/15 border-sky-500/30',
              title: 'Faster SQL for Analysts',
              desc: 'Smart column suggestions, one-click formatting, instant cancel for slow queries, and easy exports to CSV, JSON, or Parquet.',
            },
            {
              icon: Activity,
              accent: 'text-emerald-400 bg-emerald-500/15 border-emerald-500/30',
              title: 'Instant Data Health Checks',
              desc: 'Spot missing values, unusual numbers, and data gaps before they show up in a leadership report. Sample 1% to 100% of large files to keep cloud reads cheap.',
            },
            {
              icon: BookOpen,
              accent: 'text-amber-400 bg-amber-500/15 border-amber-500/30',
              title: 'Shareable Reports & Notebooks',
              desc: 'Write notes, SQL queries, and Python code together in standard Jupyter notebooks that your team can open anywhere.',
            },
            {
              icon: LayoutDashboard,
              accent: 'text-indigo-400 bg-indigo-500/15 border-indigo-500/30',
              title: 'Organized Projects & Live Dashboards',
              desc: 'Keep each initiative neat with its own files, saved queries, charts, and a live dashboard that refreshes with one click.',
            },
          ].map((card) => {
            const Icon = card.icon;
            return (
              <div
                key={card.title}
                className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-6 hover:border-cyan-400/40 transition shadow-lg"
              >
                <div className={`h-10 w-10 rounded-xl border flex items-center justify-center mb-4 ${card.accent}`}>
                  <Icon className="h-5 w-5" />
                </div>
                <h3 className="font-display text-base font-bold text-slate-900 dark:text-white">
                  {card.title}
                </h3>
                <p className="mt-2 text-xs leading-relaxed text-slate-600 dark:text-slate-400">
                  {card.desc}
                </p>
              </div>
            );
          })}
        </div>

        <div className="mt-8 text-center">
          <Link
            href="/features"
            className="inline-flex items-center gap-1.5 text-sm font-semibold text-cyan-600 dark:text-cyan-400 hover:underline"
          >
            See all features and how it works
            <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
      </section>

      {/* Open Source Quickstart */}
      <section className="mx-auto max-w-6xl px-4 sm:px-6 py-12">
        <div className="rounded-3xl border border-cyan-500/25 glass-panel p-8 sm:p-10 shadow-2xl grid grid-cols-1 lg:grid-cols-12 gap-8 items-center">
          <div className="lg:col-span-6 space-y-4">
            <div className="inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 font-mono text-[11px] font-semibold text-emerald-700 dark:text-emerald-300">
              <Code2 className="h-3.5 w-3.5" />
              PRIVATE &amp; OPEN SOURCE · MIT LICENSE
            </div>
            <h2 className="font-display text-2xl sm:text-3xl font-bold text-slate-900 dark:text-white">
              Your data stays yours. No monthly seat fees.
            </h2>
            <p className="text-sm leading-relaxed text-slate-600 dark:text-slate-300">
              Stop paying recurring software fees or sending private company files to third-party
              servers. DuckLens runs as a single app on your laptop or company server—with strong
              password encryption, fast local speed, and zero tracking.
            </p>
            <div className="flex flex-wrap gap-4 pt-1 text-xs text-slate-600 dark:text-slate-300">
              <span className="inline-flex items-center gap-1.5">
                <ShieldCheck className="h-4 w-4 text-emerald-400" /> Encrypted Cloud Keys
              </span>
              <span className="inline-flex items-center gap-1.5">
                <Zap className="h-4 w-4 text-amber-400" /> Cuts Cloud Compute Bills
              </span>
              <span className="inline-flex items-center gap-1.5">
                <FolderKanban className="h-4 w-4 text-cyan-400" /> Separate Team Workspaces
              </span>
            </div>
          </div>

          <div className="lg:col-span-6">
            <div className="rounded-2xl border border-slate-200 dark:border-white/10 bg-slate-950 p-5 shadow-xl">
              <div className="flex items-center justify-between border-b border-white/10 pb-3 mb-3">
                <span className="font-mono text-[11px] text-slate-400">Up and running in 3 simple commands</span>
                <button
                  type="button"
                  onClick={copyQuickstart}
                  className="inline-flex items-center gap-1 rounded-lg border border-white/15 bg-white/5 hover:bg-white/10 px-2.5 py-1 font-mono text-[11px] text-slate-200 cursor-pointer"
                >
                  {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
                  {copied ? 'Copied' : 'Copy'}
                </button>
              </div>
              <pre className="font-mono text-xs text-cyan-200 leading-relaxed overflow-auto">
                {QUICKSTART_CMD}
              </pre>
            </div>
          </div>
        </div>
      </section>

      {/* Bottom CTA */}
      <section className="mx-auto max-w-4xl px-4 sm:px-6 pt-10 pb-4 text-center">
        <div className="inline-flex items-center gap-1.5 text-xs font-mono text-amber-500 mb-3">
          <Sparkles className="h-3.5 w-3.5" />
          READY TO TRY IT?
        </div>
        <h2 className="font-display text-3xl font-bold text-slate-900 dark:text-white">
          Give your analysts a simpler way to query Databricks and S3.
        </h2>
        <div className="mt-6 flex flex-wrap items-center justify-center gap-3">
          <Link
            href={user ? '/workbench' : registrationEnabled ? '/register' : '/login'}
            className="inline-flex items-center gap-2 rounded-xl neon-cyan-btn px-6 py-3 text-sm font-semibold text-slate-950 transition"
          >
            {user ? 'Go to Workbench' : registrationEnabled ? 'Start Your Workspace' : 'Sign In'}
            <ArrowRight className="h-4 w-4" />
          </Link>
          <Link
            href="/faq"
            className="inline-flex items-center gap-2 rounded-xl border border-slate-300 dark:border-white/15 bg-white/70 dark:bg-white/[0.04] px-6 py-3 text-sm font-semibold text-slate-800 dark:text-slate-200 hover:border-cyan-400 transition"
          >
            Read the FAQ
          </Link>
        </div>
      </section>
    </SiteLayout>
  );
}
