import { useState, type FormEvent } from 'react';
import { Cloud, Trash2, X } from 'lucide-react';
import { apiFetch } from '../lib/csrf';
import type { S3Profile } from '../types';

interface S3ProfilesModalProps {
  open: boolean;
  onClose: () => void;
  profiles: S3Profile[];
  onCreated: (profile: S3Profile) => void;
  onDeleted: (id: number) => void;
}

export default function S3ProfilesModal({
  open,
  onClose,
  profiles,
  onCreated,
  onDeleted,
}: S3ProfilesModalProps) {
  const [name, setName] = useState('');
  const [authType, setAuthType] = useState<'credential_chain' | 'keys' | 'anonymous'>('credential_chain');
  const [region, setRegion] = useState('us-east-1');
  const [endpoint, setEndpoint] = useState('');
  const [urlStyle, setUrlStyle] = useState<'vhost' | 'path'>('vhost');
  const [awsProfile, setAwsProfile] = useState('');
  const [accessKeyId, setAccessKeyId] = useState('');
  const [secretAccessKey, setSecretAccessKey] = useState('');
  const [sessionToken, setSessionToken] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!open) return null;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);

    const res = await apiFetch<S3Profile & { message?: string; errors?: Record<string, string | string[]> }>(
      '/s3-profiles',
      {
        method: 'POST',
        body: JSON.stringify({
          name: name.trim(),
          auth_type: authType,
          region: region.trim() || 'us-east-1',
          endpoint: endpoint.trim(),
          url_style: urlStyle,
          aws_profile: awsProfile.trim(),
          access_key_id: accessKeyId.trim(),
          secret_access_key: secretAccessKey,
          session_token: sessionToken,
        }),
      },
    );

    setSubmitting(false);

    if (!res.ok) {
      const firstErr = res.data.errors ? Object.values(res.data.errors)[0] : null;
      const msg = Array.isArray(firstErr)
        ? firstErr[0]
        : firstErr ?? res.data.message ?? 'Failed to save S3 profile.';
      setError(msg);
      return;
    }

    onCreated(res.data);
    setName('');
    setAccessKeyId('');
    setSecretAccessKey('');
    setSessionToken('');
  }

  async function removeProfile(id: number) {
    const res = await apiFetch(`/s3-profiles/${id}`, { method: 'DELETE' });
    if (res.ok) {
      onDeleted(id);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-2xl rounded-2xl border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 shadow-xl max-h-[90vh] flex flex-col"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-zinc-200 dark:border-zinc-800 px-5 py-4">
          <div className="flex items-center gap-2">
            <Cloud className="h-4 w-4 text-amber-500" />
            <h2 className="text-sm font-semibold text-zinc-900 dark:text-zinc-100">
              S3 Connections &amp; Secrets
            </h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-zinc-400 hover:text-zinc-600 dark:hover:text-zinc-200 cursor-pointer"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="overflow-auto p-5 space-y-6">
          {profiles.length > 0 && (
            <div className="space-y-2">
              <p className="text-xs font-semibold uppercase tracking-wide text-zinc-500">
                Saved Profiles
              </p>
              <div className="divide-y divide-zinc-200 dark:divide-zinc-800 rounded-xl border border-zinc-200 dark:border-zinc-800">
                {profiles.map((p) => (
                  <div key={p.id} className="flex items-center justify-between px-3.5 py-2.5 text-xs">
                    <div>
                      <span className="font-semibold text-zinc-900 dark:text-zinc-100">{p.name}</span>
                      <span className="ml-2 rounded bg-zinc-100 dark:bg-zinc-800 px-1.5 py-0.5 font-mono text-[10px] text-zinc-600 dark:text-zinc-400">
                        {p.auth_type}
                      </span>
                      <span className="ml-2 text-zinc-500">{p.region}</span>
                      {p.endpoint && (
                        <span className="ml-2 font-mono text-[11px] text-zinc-400">{p.endpoint}</span>
                      )}
                    </div>
                    <button
                      type="button"
                      onClick={() => removeProfile(p.id)}
                      className="rounded p-1 text-zinc-400 hover:text-rose-500 cursor-pointer"
                      title="Delete profile"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          )}

          <form onSubmit={submit} className="space-y-3.5">
            <p className="text-xs font-semibold uppercase tracking-wide text-zinc-500">
              Add New S3 Profile
            </p>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                  Profile Name
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  required
                  placeholder="prod-aws"
                  className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-950 px-3 py-2 text-xs"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                  Auth Method
                </label>
                <select
                  value={authType}
                  onChange={(e) => setAuthType(e.target.value as 'credential_chain' | 'keys' | 'anonymous')}
                  className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-950 px-3 py-2 text-xs"
                >
                  <option value="credential_chain">AWS Credential Chain / Profile</option>
                  <option value="keys">Explicit Access Keys</option>
                  <option value="anonymous">Anonymous (Public Bucket)</option>
                </select>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-3">
              <div>
                <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                  Region
                </label>
                <input
                  type="text"
                  value={region}
                  onChange={(e) => setRegion(e.target.value)}
                  placeholder="us-east-1"
                  className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-950 px-3 py-2 font-mono text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                  Custom Endpoint (optional)
                </label>
                <input
                  type="text"
                  value={endpoint}
                  onChange={(e) => setEndpoint(e.target.value)}
                  placeholder="s3.amazonaws.com"
                  className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-950 px-3 py-2 font-mono text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                  URL Style
                </label>
                <select
                  value={urlStyle}
                  onChange={(e) => setUrlStyle(e.target.value as 'vhost' | 'path')}
                  className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-950 px-3 py-2 text-xs"
                >
                  <option value="vhost">Virtual Host (AWS)</option>
                  <option value="path">Path Style (MinIO/R2)</option>
                </select>
              </div>
            </div>

            {authType === 'credential_chain' && (
              <div>
                <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                  AWS CLI Profile Name (optional, defaults to default chain)
                </label>
                <input
                  type="text"
                  value={awsProfile}
                  onChange={(e) => setAwsProfile(e.target.value)}
                  placeholder="default"
                  className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-950 px-3 py-2 font-mono text-xs"
                />
              </div>
            )}

            {authType === 'keys' && (
              <div className="space-y-3 rounded-lg border border-zinc-200 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-950/60 p-3">
                <p className="text-[11px] text-zinc-500">
                  Secrets are encrypted at rest with AES-256 and never returned in API responses.
                </p>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                      Access Key ID
                    </label>
                    <input
                      type="text"
                      value={accessKeyId}
                      onChange={(e) => setAccessKeyId(e.target.value)}
                      required
                      className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-900 px-3 py-1.5 font-mono text-xs"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                      Secret Access Key
                    </label>
                    <input
                      type="password"
                      value={secretAccessKey}
                      onChange={(e) => setSecretAccessKey(e.target.value)}
                      required
                      className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-900 px-3 py-1.5 font-mono text-xs"
                    />
                  </div>
                </div>
                <div>
                  <label className="block text-xs font-medium text-zinc-700 dark:text-zinc-300 mb-1">
                    Session Token (optional)
                  </label>
                  <input
                    type="password"
                    value={sessionToken}
                    onChange={(e) => setSessionToken(e.target.value)}
                    className="w-full rounded-lg border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-900 px-3 py-1.5 font-mono text-xs"
                  />
                </div>
              </div>
            )}

            {error && (
              <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-600 dark:text-rose-400">
                {error}
              </div>
            )}

            <div className="flex justify-end gap-2 pt-1">
              <button
                type="submit"
                disabled={submitting}
                className="rounded-lg bg-amber-500 hover:bg-amber-400 disabled:opacity-50 px-4 py-2 text-xs font-semibold text-zinc-950 cursor-pointer"
              >
                {submitting ? 'Saving...' : 'Save S3 Profile'}
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  );
}
