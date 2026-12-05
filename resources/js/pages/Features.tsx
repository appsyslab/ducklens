import { Head, Link, usePage } from '@inertiajs/react';
import {
  Activity,
  ArrowRight,
  BookOpen,
  CheckCircle2,
  Cloud,
  FileArchive,
  FolderKanban,
  Layers,
  LayoutDashboard,
  ShieldCheck,
  Terminal,
} from 'lucide-react';
import SiteLayout from '../components/SiteLayout';
import type { User } from '../types';

const FEATURE_SECTIONS = [
  {
    badge: 'CONNECT DATA',
    title: 'Open Local Files, ZIP Folders & Cloud Storage in Seconds',
    icon: FileArchive,
    color: 'text-cyan-400',
    desc: 'Skip the setup and start exploring your data right where it already lives.',
    bullets: [
      'Pick CSV and Parquet files straight from your computer—no need to upload them to an outside cloud',
      'Drop in a .zip folder and DuckLens automatically unpacks and lists every data file inside',
      'Browse folders in Amazon S3, Cloudflare R2, or MinIO just like a local drive',
      'Handles messy real-world files with easy settings for folders, headers, and mismatched columns',
    ],
  },
  {
    badge: 'DATABRICKS',
    title: 'Connect Directly to Databricks Unity Catalog',
    icon: Layers,
    color: 'text-orange-400',
    desc: 'Get more value from your Databricks data by exploring tables quickly—without paying to keep big cloud clusters running.',
    bullets: [
      'Connects to Databricks Unity Catalog and Delta tables out of the box',
      'Browse your company’s catalogs, schemas, and tables in a clean sidebar',
      'Preview rows, check data quality, or start a SQL query on any table in one click',
      'Combine official Databricks tables with local spreadsheets or S3 files in the same query',
    ],
  },
  {
    badge: 'SQL WORKBENCH',
    title: 'A Clean SQL Editor Built for Speed and Control',
    icon: Terminal,
    color: 'text-sky-400',
    desc: 'Help analysts move faster while keeping cloud scans safe and predictable.',
    bullets: [
      'Automatic table and column suggestions as you type',
      'Run just a highlighted section of SQL and format messy queries with a single shortcut',
      'Cancel any slow cloud query immediately with one click',
      'Sort and filter results right on screen, then download as CSV, JSON, or Parquet',
    ],
  },
  {
    badge: 'DATA QUALITY',
    title: 'One-Click Data Health Checks & Cost-Safe Sampling',
    icon: Activity,
    color: 'text-emerald-400',
    desc: 'Spot missing numbers, errors, and outliers before they make it into a leadership presentation.',
    bullets: [
      'Run a full column summary on any file, Databricks table, or query result in one click',
      'Clear color-coded bars show which columns have missing values',
      'Simple visual ranges (min, middle, max) make unusual values easy to spot',
      'Choose to scan 1%, 10%, 25%, or 100% of huge S3 buckets so you never rack up surprise cloud bills',
    ],
  },
  {
    badge: 'NOTEBOOKS',
    title: 'Standard Jupyter Notebooks with SQL and Python Together',
    icon: BookOpen,
    color: 'text-amber-400',
    desc: 'Keep written notes, SQL queries, and Python analysis together in one repeatable document.',
    bullets: [
      'Built-in Python 3 remembers your variables and calculations from step to step',
      'SQL results flow straight into Python—no manual exporting or re-importing',
      'Click Run All to refresh an entire report from top to bottom',
      'Import and export standard .ipynb files that work in JupyterLab and VS Code',
    ],
  },
  {
    badge: 'PROJECTS & DASHBOARDS',
    title: 'Organized Workspaces and Live Dashboards',
    icon: LayoutDashboard,
    color: 'text-indigo-400',
    desc: 'Replace scattered spreadsheets and one-off scripts with clean, shareable project spaces.',
    bullets: [
      'Group files, saved queries, snapshots, charts, and notebooks by project',
      'Turn any SQL result into a Bar, Line, or Area chart in seconds',
      'Pin key numbers and charts to a dashboard and update everything with one click',
      'Each user has their own private login, and all cloud keys are encrypted on disk',
    ],
  },
];

export default function Features() {
  const { props } = usePage<{ auth?: { user?: User } }>();
  const user = props.auth?.user;

  return (
    <SiteLayout active="features">
      <Head title="Features" />

      <section className="mx-auto max-w-6xl px-4 sm:px-6 pt-16 pb-10 text-center">
        <p className="font-mono text-xs font-semibold uppercase tracking-widest text-cyan-600 dark:text-cyan-400">
          Features &amp; Benefits
        </p>
        <h1 className="mt-2 font-display text-4xl sm:text-5xl font-bold text-slate-900 dark:text-white">
          A simpler way for analysts to query Databricks, S3, and local files.
        </h1>
        <p className="mt-4 text-base text-slate-600 dark:text-slate-300 max-w-2xl mx-auto">
          DuckLens runs directly on your computer or private server using DuckDB—giving analysts
          SQL queries, Jupyter notebooks, data quality checks, and charts in one lightweight tool.
        </p>
      </section>

      {/* Feature Deep-Dive Grid */}
      <section className="mx-auto max-w-6xl px-4 sm:px-6 py-8 grid grid-cols-1 md:grid-cols-2 gap-6">
        {FEATURE_SECTIONS.map((sec) => {
          const Icon = sec.icon;
          return (
            <div
              key={sec.title}
              className="rounded-2xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-7 shadow-xl flex flex-col justify-between"
            >
              <div>
                <div className="flex items-center justify-between mb-4">
                  <span className="font-mono text-[10px] font-semibold uppercase tracking-widest text-slate-500 dark:text-slate-400">
                    {sec.badge}
                  </span>
                  <Icon className={`h-5 w-5 ${sec.color}`} />
                </div>
                <h2 className="font-display text-xl font-bold text-slate-900 dark:text-white">
                  {sec.title}
                </h2>
                <p className="mt-2 text-xs leading-relaxed text-slate-600 dark:text-slate-300">
                  {sec.desc}
                </p>

                <ul className="mt-5 space-y-2.5">
                  {sec.bullets.map((b) => (
                    <li key={b} className="flex items-start gap-2.5 text-xs text-slate-700 dark:text-slate-300">
                      <CheckCircle2 className="h-4 w-4 text-cyan-500 dark:text-cyan-400 shrink-0 mt-0.5" />
                      <span>{b}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          );
        })}
      </section>

      {/* Native vs WASM Comparison */}
      <section className="mx-auto max-w-6xl px-4 sm:px-6 py-12">
        <div className="rounded-3xl border border-slate-200/80 dark:border-white/[0.08] glass-panel p-8 shadow-xl">
          <div className="flex items-center gap-2 mb-2">
            <ShieldCheck className="h-5 w-5 text-emerald-400" />
            <h2 className="font-display text-2xl font-bold text-slate-900 dark:text-white">
              Why Run Locally Instead of Inside a Web Browser?
            </h2>
          </div>
          <p className="text-xs text-slate-600 dark:text-slate-400 mb-6">
            Browser-only data tools hit memory limits quickly and get blocked by cloud security
            rules. DuckLens runs a lightweight local server so your team can handle real company
            datasets without hitting walls.
          </p>

          <div className="overflow-auto">
            <table className="w-full text-left text-xs border-collapse">
              <thead>
                <tr className="border-b border-slate-200 dark:border-white/10 font-mono text-[11px] text-slate-500">
                  <th className="py-3 pr-4">What Matters</th>
                  <th className="py-3 px-4 text-cyan-600 dark:text-cyan-400">DuckLens (Runs Locally)</th>
                  <th className="py-3 pl-4">Browser-Only Tools</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200/60 dark:divide-white/[0.06]">
                {[
                  ['Large Datasets', 'Uses your full computer memory and disk', 'Crashes past 2–4 GB in a browser tab'],
                  ['Amazon S3 / R2 / MinIO', 'Connects directly using your AWS login', 'Often blocked by browser security limits'],
                  ['Databricks Unity Catalog', 'Supported out of the box', 'Not supported in browser tools'],
                  ['Local Files & Folders', 'Reads files straight from disk—no re-uploading', 'Requires uploading files one by one'],
                  ['Python Notebooks', 'Fast local Python 3 connected to your SQL', 'Slow, limited browser-based Python'],
                ].map(([cap, nativeVal, wasmVal]) => (
                  <tr key={cap}>
                    <td className="py-3 pr-4 font-semibold text-slate-900 dark:text-white">{cap}</td>
                    <td className="py-3 px-4 text-emerald-700 dark:text-emerald-300 font-medium">{nativeVal}</td>
                    <td className="py-3 pl-4 text-slate-500 dark:text-slate-400">{wasmVal}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-4xl px-4 sm:px-6 pt-6 text-center">
        <Link
          href={user ? '/workbench' : '/register'}
          className="inline-flex items-center gap-2 rounded-xl neon-cyan-btn px-6 py-3 text-sm font-semibold text-slate-950 transition"
        >
          {user ? 'Open Workbench' : 'Start Your Workspace'}
          <ArrowRight className="h-4 w-4" />
        </Link>
      </section>
    </SiteLayout>
  );
}
