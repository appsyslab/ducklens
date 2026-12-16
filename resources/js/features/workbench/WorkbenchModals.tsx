import { memo } from 'react';
import AddSourceModal from '../../components/AddSourceModal';
import S3ProfilesModal from '../../components/S3ProfilesModal';
import UCConnectionsModal from '../../components/UCConnectionsModal';
import WorkspacesModal from '../../components/WorkspacesModal';
import type { DataSource, S3Profile, UCConnection, Workspace } from '../../types';

export interface WorkbenchModalsProps {
  activeWorkspace: Workspace;
  workspaces: Workspace[];
  demoPath: string;
  s3Profiles: S3Profile[];
  ucConnections: UCConnection[];
  showAddSource: boolean;
  showS3Modal: boolean;
  showUCModal: boolean;
  showWorkspacesModal: boolean;
  onCloseAddSource: () => void;
  onCloseS3Modal: () => void;
  onCloseUCModal: () => void;
  onCloseWorkspacesModal: () => void;
  onSourcesCreated: (newSources: DataSource[]) => void;
  onS3ProfileCreated: (p: S3Profile) => void;
  onS3ProfileDeleted: (id: number) => void;
  onUCConnectionCreated: (c: UCConnection) => void;
  onUCConnectionDeleted: (id: number) => void;
  onSelectWorkspace: (ws: Workspace) => void;
  onWorkspaceCreated: (ws: Workspace) => void;
  onWorkspaceDeleted: (id: number) => void;
}

function WorkbenchModals({
  activeWorkspace,
  workspaces,
  demoPath,
  s3Profiles,
  ucConnections,
  showAddSource,
  showS3Modal,
  showUCModal,
  showWorkspacesModal,
  onCloseAddSource,
  onCloseS3Modal,
  onCloseUCModal,
  onCloseWorkspacesModal,
  onSourcesCreated,
  onS3ProfileCreated,
  onS3ProfileDeleted,
  onUCConnectionCreated,
  onUCConnectionDeleted,
  onSelectWorkspace,
  onWorkspaceCreated,
  onWorkspaceDeleted,
}: WorkbenchModalsProps) {
  return (
    <>
      <AddSourceModal
        open={showAddSource}
        onClose={onCloseAddSource}
        onCreated={onSourcesCreated}
        s3Profiles={s3Profiles}
        workspaceId={activeWorkspace.id}
        demoPath={demoPath}
      />

      <S3ProfilesModal
        open={showS3Modal}
        onClose={onCloseS3Modal}
        profiles={s3Profiles}
        onCreated={onS3ProfileCreated}
        onDeleted={onS3ProfileDeleted}
      />

      <UCConnectionsModal
        open={showUCModal}
        onClose={onCloseUCModal}
        connections={ucConnections}
        onCreated={onUCConnectionCreated}
        onDeleted={onUCConnectionDeleted}
      />

      <WorkspacesModal
        open={showWorkspacesModal}
        onClose={onCloseWorkspacesModal}
        workspaces={workspaces}
        activeWorkspace={activeWorkspace}
        onSelect={onSelectWorkspace}
        onCreated={onWorkspaceCreated}
        onDeleted={onWorkspaceDeleted}
      />
    </>
  );
}

export default memo(WorkbenchModals);
