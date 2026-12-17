import { render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { CloudContext, StorageStats, Workspace } from '../../types';
import StorageWidget from '../storage/StorageWidget';
import WorkbenchHeader from './WorkbenchHeader';

vi.mock('@inertiajs/react', () => ({
  Link: ({ href, children, ...rest }: { href: string; children: ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

const workspace: Workspace = {
  id: 1,
  user_id: 1,
  name: 'Analytics',
  description: '',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const storageStats: StorageStats = {
  workspace_id: 1,
  mode: 'local',
  used_bytes: 1024 * 1024,
  quota_bytes: 10 * 1024 * 1024,
  free_disk_bytes: 50 * 1024 * 1024,
  min_free_disk_bytes: 1024 * 1024,
  location: '/tmp/analytics.duckdb',
  can_compact: true,
  can_reset: true,
};

const testUser = {
  id: 1,
  name: 'Ada',
  email: 'ada@example.com',
  email_verified_at: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
};

const noop = () => {};

describe('Optional Inertia cloud prop slots', () => {
  it('renders org badge, plan, Team, and Billing links in WorkbenchHeader when cloud is provided', () => {
    const cloud: CloudContext = {
      org_name: 'Acme Data',
      plan: 'pro',
      team_url: '/org/team',
      billing_url: '/org/billing',
    };

    render(
      <WorkbenchHeader
        activeWorkspace={workspace}
        ucConnectionCount={0}
        s3ProfileCount={0}
        dark={true}
        user={testUser}
        cloud={cloud}
        onOpenWorkspaces={noop}
        onOpenUC={noop}
        onOpenS3={noop}
        onToggleTheme={noop}
        onLogout={noop}
      />,
    );

    expect(screen.getByText('Acme Data')).toBeInTheDocument();
    expect(screen.getByText('pro')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Team' })).toHaveAttribute('href', '/org/team');
    expect(screen.getByRole('link', { name: 'Billing' })).toHaveAttribute('href', '/org/billing');
  });

  it('omits cloud elements cleanly in WorkbenchHeader when cloud is undefined', () => {
    render(
      <WorkbenchHeader
        activeWorkspace={workspace}
        ucConnectionCount={0}
        s3ProfileCount={0}
        dark={true}
        user={testUser}
        onOpenWorkspaces={noop}
        onOpenUC={noop}
        onOpenS3={noop}
        onToggleTheme={noop}
        onLogout={noop}
      />,
    );

    expect(screen.queryByRole('link', { name: 'Team' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Billing' })).not.toBeInTheDocument();
    expect(screen.getByText('Analytics')).toBeInTheDocument();
  });

  it('renders storage_banner in StorageWidget when provided and omits it when undefined', () => {
    const { rerender } = render(
      <StorageWidget
        storageStats={storageStats}
        compacting={false}
        resetting={false}
        notice={null}
        cloud={{ storage_banner: 'Managed storage quota: 50 GB' }}
        onCompact={noop}
        onReset={noop}
      />,
    );

    expect(screen.getByText('Managed storage quota: 50 GB')).toBeInTheDocument();

    rerender(
      <StorageWidget
        storageStats={storageStats}
        compacting={false}
        resetting={false}
        notice={null}
        onCompact={noop}
        onReset={noop}
      />,
    );

    expect(screen.queryByText('Managed storage quota: 50 GB')).not.toBeInTheDocument();
  });
});
