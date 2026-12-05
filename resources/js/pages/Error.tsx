import { Link } from '@inertiajs/react';

export default function ErrorPage({ status }: { status?: number }) {
  const titles: Record<number, string> = {
    403: 'Forbidden',
    404: 'Page Not Found',
    419: 'Session Expired',
    500: 'Server Error',
    503: 'Service Unavailable',
  };

  return (
    <div className="min-h-screen flex items-center justify-center bg-zinc-50 dark:bg-zinc-950 px-6">
      <div className="text-center max-w-md">
        <p className="text-sm font-mono font-semibold text-amber-600 dark:text-amber-400">
          {status ?? 500}
        </p>
        <h1 className="mt-2 text-2xl font-bold text-zinc-900 dark:text-zinc-100">
          {titles[status ?? 500] ?? 'Something went wrong'}
        </h1>
        <p className="mt-2 text-sm text-zinc-600 dark:text-zinc-400">
          Please try again or return to the workbench.
        </p>
        <Link
          href="/"
          className="mt-6 inline-flex items-center rounded-lg bg-amber-500 px-4 py-2 text-sm font-semibold text-zinc-950 hover:bg-amber-400 transition"
        >
          Back to Workbench
        </Link>
      </div>
    </div>
  );
}
