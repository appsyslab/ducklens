import { Head, Link, useForm } from '@inertiajs/react';
import { Cpu, Lock, Mail, User } from 'lucide-react';
import type { FormEvent } from 'react';

export default function Register() {
  const { data, setData, post, processing, errors } = useForm({
    name: '',
    email: '',
    password: '',
    password_confirmation: '',
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    post('/register');
  }

  return (
    <>
      <Head title="Create Account" />
      <div className="min-h-screen flex items-center justify-center cyber-bg px-4">
        <div className="w-full max-w-md">
          <Link href="/" className="flex items-center justify-center gap-3 mb-8 group">
            <div className="h-11 w-11 rounded-2xl bg-gradient-to-br from-cyan-400 via-sky-500 to-indigo-600 flex items-center justify-center text-slate-950 shadow-[0_0_28px_rgba(34,211,238,0.45)] group-hover:scale-105 transition">
              <Cpu className="h-6 w-6" />
            </div>
            <div>
              <h1 className="font-display text-2xl font-bold tracking-tight text-slate-900 dark:text-white">
                Duck<span className="text-cyan-500 dark:text-cyan-400">Lens</span>
              </h1>
              <p className="text-xs font-mono text-slate-500 dark:text-slate-400">
                QUERIES &amp; NOTEBOOKS FOR DATABRICKS, S3 &amp; LOCAL FILES
              </p>
            </div>
          </Link>

          <div className="rounded-2xl border border-slate-200 dark:border-cyan-500/20 glass-panel p-7 shadow-2xl">
            <h2 className="font-display text-lg font-bold text-slate-900 dark:text-white">
              Create Your Workspace
            </h2>
            <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
              Explore local files, cloud storage, and Databricks in one private place.
            </p>

            <form onSubmit={submit} className="mt-6 space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1.5">
                  Full name
                </label>
                <div className="relative">
                  <User className="h-4 w-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
                  <input
                    type="text"
                    value={data.name}
                    onChange={(e) => setData('name', e.target.value)}
                    required
                    autoFocus
                    placeholder="Ada Lovelace"
                    className="w-full rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 pl-9 pr-3 py-2.5 text-sm text-slate-900 dark:text-white placeholder:text-slate-500 focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
                  />
                </div>
                {errors.name && (
                  <p className="mt-1 text-xs text-rose-400">{errors.name}</p>
                )}
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1.5">
                  Email address
                </label>
                <div className="relative">
                  <Mail className="h-4 w-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
                  <input
                    type="email"
                    value={data.email}
                    onChange={(e) => setData('email', e.target.value)}
                    required
                    placeholder="you@company.com"
                    className="w-full rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 pl-9 pr-3 py-2.5 text-sm text-slate-900 dark:text-white placeholder:text-slate-500 focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
                  />
                </div>
                {errors.email && (
                  <p className="mt-1 text-xs text-rose-400">{errors.email}</p>
                )}
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1.5">
                  Password
                </label>
                <div className="relative">
                  <Lock className="h-4 w-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
                  <input
                    type="password"
                    value={data.password}
                    onChange={(e) => setData('password', e.target.value)}
                    required
                    minLength={8}
                    placeholder="At least 8 characters"
                    className="w-full rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 pl-9 pr-3 py-2.5 text-sm text-slate-900 dark:text-white placeholder:text-slate-500 focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
                  />
                </div>
                {errors.password && (
                  <p className="mt-1 text-xs text-rose-400">{errors.password}</p>
                )}
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1.5">
                  Confirm password
                </label>
                <div className="relative">
                  <Lock className="h-4 w-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
                  <input
                    type="password"
                    value={data.password_confirmation}
                    onChange={(e) => setData('password_confirmation', e.target.value)}
                    required
                    minLength={8}
                    placeholder="Repeat password"
                    className="w-full rounded-xl border border-slate-300 dark:border-white/10 bg-white dark:bg-black/40 pl-9 pr-3 py-2.5 text-sm text-slate-900 dark:text-white placeholder:text-slate-500 focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-500/20"
                  />
                </div>
              </div>

              <button
                type="submit"
                disabled={processing}
                className="w-full rounded-xl neon-cyan-btn disabled:opacity-60 px-4 py-2.5 text-sm font-semibold text-slate-950 transition cursor-pointer"
              >
                {processing ? 'Provisioning...' : 'Create Workspace'}
              </button>
            </form>

            <p className="mt-6 text-center text-xs text-slate-500 dark:text-slate-400">
              Already registered?{' '}
              <Link
                href="/login"
                className="font-semibold text-cyan-600 dark:text-cyan-400 hover:underline"
              >
                Sign in
              </Link>
            </p>
          </div>
        </div>
      </div>
    </>
  );
}
