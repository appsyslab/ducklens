import { Head, Link, usePage } from '@inertiajs/react';
import { ArrowRight, ChevronDown, HelpCircle } from 'lucide-react';
import { useState } from 'react';
import SiteLayout from '../components/SiteLayout';
import type { User } from '../types';

interface FaqItem {
  category: 'Cost & Value' | 'Data & Cloud' | 'Notebooks & Reports' | 'Security & Privacy';
  q: string;
  a: string;
}

const FAQS: FaqItem[] = [
  {
    category: 'Cost & Value',
    q: 'What does DuckLens cost?',
    a: 'DuckLens is free and open source under the MIT License. There are no per-user fees, no usage markups, and no vendor lock-in. You can run it on laptops or host it on your own company server, and your IT team can inspect every line of code.',
  },
  {
    category: 'Cost & Value',
    q: 'How does DuckLens help lower our cloud data bills?',
    a: 'Day-to-day data checks and quick questions often make up a big part of cloud warehouse bills. DuckLens runs those queries on your own machine instead of a paid cloud cluster—and lets you sample 1% to 25% of large S3 folders so you avoid expensive full scans.',
  },
  {
    category: 'Cost & Value',
    q: 'Does any company data leave our network?',
    a: 'Never. DuckLens runs entirely on your computer or private server. Nothing is uploaded to an outside service, and there is zero tracking.',
  },
  {
    category: 'Data & Cloud',
    q: 'What kinds of files and cloud storage work with DuckLens?',
    a: 'DuckLens works with CSV, TSV, Parquet, zipped folders (.zip), Amazon S3, Cloudflare R2, MinIO, and Databricks Unity Catalog tables.',
  },
  {
    category: 'Data & Cloud',
    q: 'How does DuckLens work with our Databricks setup?',
    a: 'Enter your Databricks workspace URL and token once. DuckLens encrypts the token, shows your catalogs and tables in the sidebar, and lets you preview, summarize, or join Databricks tables with local spreadsheets and S3 files.',
  },
  {
    category: 'Data & Cloud',
    q: 'How do we stop someone from accidentally scanning a massive S3 bucket?',
    a: 'Data health summaries include a simple sample picker (1%, 10%, 25%, or 100%) so you can check huge folders cheaply. If any SQL query takes too long, you can stop it immediately with one click.',
  },
  {
    category: 'Notebooks & Reports',
    q: 'Can we share DuckLens notebooks with team members who use Jupyter or VS Code?',
    a: 'Yes. DuckLens saves and opens standard Jupyter Notebook (.ipynb) files. Anything your team builds here can be opened in JupyterLab or VS Code with no rework.',
  },
  {
    category: 'Notebooks & Reports',
    q: 'How do SQL and Python work together in a notebook?',
    a: 'You can run a SQL query in one step and immediately use its results in Python in the next step. Clicking Run All refreshes the whole notebook from top to bottom.',
  },
  {
    category: 'Notebooks & Reports',
    q: 'Can we export results or build simple dashboards?',
    a: 'Yes. Any query result can be downloaded as CSV, JSON, or Parquet in one click—or turned into a chart and pinned to a live project dashboard.',
  },
  {
    category: 'Security & Privacy',
    q: 'How are our Amazon S3 keys and Databricks tokens kept safe?',
    a: 'All saved keys and tokens are encrypted on disk with AES-256 and are never sent back to the browser or written to logs. You can also use your existing AWS login profiles without saving any keys in DuckLens.',
  },
  {
    category: 'Security & Privacy',
    q: 'Can multiple people use the same DuckLens server safely?',
    a: 'Yes. Every person signs into their own account. Files, workspaces, saved queries, notebooks, dashboards, and cloud keys stay private to each user.',
  },
];

const CATEGORIES = ['All', 'Cost & Value', 'Data & Cloud', 'Notebooks & Reports', 'Security & Privacy'] as const;

export default function Faq() {
  const { props } = usePage<{ auth?: { user?: User } }>();
  const user = props.auth?.user;

  const [category, setCategory] = useState<(typeof CATEGORIES)[number]>('All');
  const [openIdx, setOpenIdx] = useState<number | null>(0);

  const visible =
    category === 'All' ? FAQS : FAQS.filter((item) => item.category === category);

  return (
    <SiteLayout active="faq">
      <Head title="FAQ" />

      <section className="mx-auto max-w-4xl px-4 sm:px-6 pt-16 pb-10 text-center">
        <div className="inline-flex items-center gap-1.5 rounded-full border border-cyan-500/30 bg-cyan-500/10 px-3 py-1 font-mono text-[11px] font-semibold text-cyan-700 dark:text-cyan-300 mb-4">
          <HelpCircle className="h-3.5 w-3.5" />
          FREQUENTLY ASKED QUESTIONS
        </div>
        <h1 className="font-display text-4xl sm:text-5xl font-bold text-slate-900 dark:text-white">
          Simple Answers for Leaders &amp; Teams
        </h1>
        <p className="mt-3 text-sm sm:text-base text-slate-600 dark:text-slate-300">
          Clear details on pricing, cloud cost savings, Databricks support, and how your data stays
          private.
        </p>

        {/* Category Filter Pills */}
        <div className="mt-8 flex flex-wrap items-center justify-center gap-2">
          {CATEGORIES.map((cat) => (
            <button
              key={cat}
              type="button"
              onClick={() => {
                setCategory(cat);
                setOpenIdx(0);
              }}
              className={`rounded-xl px-3.5 py-1.5 text-xs font-semibold transition cursor-pointer ${
                category === cat
                  ? 'neon-cyan-btn text-slate-950'
                  : 'border border-slate-200 dark:border-white/10 bg-white/60 dark:bg-white/[0.04] text-slate-600 dark:text-slate-300 hover:border-cyan-400'
              }`}
            >
              {cat}
            </button>
          ))}
        </div>
      </section>

      <section className="mx-auto max-w-3xl px-4 sm:px-6 pb-12 space-y-3">
        {visible.map((item, idx) => {
          const isOpen = openIdx === idx;
          return (
            <div
              key={item.q}
              className={`rounded-2xl border transition glass-panel overflow-hidden ${
                isOpen
                  ? 'border-cyan-500/40 shadow-lg shadow-cyan-500/5'
                  : 'border-slate-200/80 dark:border-white/[0.08]'
              }`}
            >
              <button
                type="button"
                onClick={() => setOpenIdx(isOpen ? null : idx)}
                className="flex w-full items-center justify-between gap-4 px-5 py-4 text-left cursor-pointer"
              >
                <div>
                  <span className="font-mono text-[10px] uppercase tracking-wider text-cyan-600 dark:text-cyan-400">
                    {item.category}
                  </span>
                  <h3 className="mt-0.5 font-display text-sm sm:text-base font-semibold text-slate-900 dark:text-white">
                    {item.q}
                  </h3>
                </div>
                <ChevronDown
                  className={`h-4 w-4 shrink-0 text-slate-400 transition-transform ${
                    isOpen ? 'rotate-180 text-cyan-400' : ''
                  }`}
                />
              </button>
              {isOpen && (
                <div className="border-t border-slate-200/70 dark:border-white/[0.06] px-5 py-4 text-xs sm:text-sm leading-relaxed text-slate-600 dark:text-slate-300">
                  {item.a}
                </div>
              )}
            </div>
          );
        })}

        <div className="pt-8 text-center">
          <Link
            href={user ? '/workbench' : '/register'}
            className="inline-flex items-center gap-2 rounded-xl neon-cyan-btn px-6 py-3 text-sm font-semibold text-slate-950 transition"
          >
            {user ? 'Open Workbench' : 'Start Your Workspace'}
            <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
      </section>
    </SiteLayout>
  );
}
