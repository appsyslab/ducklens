import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch, getXsrfToken } from '../../lib/csrf';
import type { DataSource } from '../../types';
import {
  SUPPORTED_DROP_FORMAT_LABELS,
  buildPreviewSQL,
  deriveAliasFromFileName,
  detectDroppedFormat,
  extractDroppedLocalPath,
  hasDraggedFiles,
  isAttachedDBFormat,
  readStoredAutoSummarize,
  shouldTriggerSummarize,
  writeStoredAutoSummarize,
} from './fileDropUtils';

export interface UseGlobalFileDropOptions {
  workspaceId: number;
  existingSources: DataSource[];
  onSourcesCreated: (sources: DataSource[]) => void;
  onRunPreview: (sql: string) => void;
  onSummarizeSource: (source: DataSource) => void;
  onAttachedDBCreated?: (source: DataSource) => void;
  onError?: (msg: string | null) => void;
}

export interface GlobalFileDropState {
  isDragging: boolean;
  uploading: boolean;
  statusMessage: string | null;
  autoSummarize: boolean;
  setAutoSummarize: (enabled: boolean) => void;
}

export function useGlobalFileDrop({
  workspaceId,
  existingSources,
  onSourcesCreated,
  onRunPreview,
  onSummarizeSource,
  onAttachedDBCreated,
  onError,
}: UseGlobalFileDropOptions): GlobalFileDropState {
  const [isDragging, setIsDragging] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [statusMessage, setStatusMessage] = useState<string | null>(null);
  const [autoSummarize, setAutoSummarizeState] = useState<boolean>(readStoredAutoSummarize);

  const dragDepthRef = useRef(0);
  const existingSourcesRef = useRef(existingSources);
  existingSourcesRef.current = existingSources;
  const autoSummarizeRef = useRef(autoSummarize);
  autoSummarizeRef.current = autoSummarize;

  const callbacksRef = useRef({
    onSourcesCreated,
    onRunPreview,
    onSummarizeSource,
    onAttachedDBCreated,
    onError,
  });
  callbacksRef.current = {
    onSourcesCreated,
    onRunPreview,
    onSummarizeSource,
    onAttachedDBCreated,
    onError,
  };

  const setAutoSummarize = useCallback((enabled: boolean) => {
    setAutoSummarizeState(enabled);
    writeStoredAutoSummarize(enabled);
  }, []);

  const handleFilesDropped = useCallback(
    async (fileList: FileList | File[]) => {
      const files = Array.from(fileList);
      if (files.length === 0) return;

      const accepted: Array<{ file: File; format: NonNullable<ReturnType<typeof detectDroppedFormat>> }> = [];
      const rejected: string[] = [];

      for (const file of files) {
        const format = detectDroppedFormat(file.name);
        if (format) {
          accepted.push({ file, format });
        } else {
          rejected.push(file.name);
        }
      }

      if (accepted.length === 0) {
        callbacksRef.current.onError?.(
          `Unsupported file type (${rejected.join(', ')}). Supported: ${SUPPORTED_DROP_FORMAT_LABELS.join(', ')}.`,
        );
        return;
      }

      callbacksRef.current.onError?.(null);
      setUploading(true);
      setStatusMessage(
        accepted.length === 1
          ? `Registering ${accepted[0].file.name}...`
          : `Registering ${accepted.length} dropped files...`,
      );

      const usedNames = new Set(existingSourcesRef.current.map((s) => s.name.toLowerCase()));
      const created: DataSource[] = [];
      const errors: string[] = [];

      for (const { file, format } of accepted) {
        try {
          if (format === 'zip') {
            const formData = new FormData();
            formData.append('file', file);
            formData.append('workspace_id', String(workspaceId));
            const res = await fetch('/sources/upload-zip', {
              method: 'POST',
              headers: {
                Accept: 'application/json',
                'X-XSRF-TOKEN': getXsrfToken(),
              },
              credentials: 'same-origin',
              body: formData,
            });
            const data = (await res.json().catch(() => ({}))) as {
              sources?: DataSource[];
              error?: string;
              message?: string;
            };
            if (!res.ok || !data.sources) {
              errors.push(data.error ?? data.message ?? `Failed to upload ${file.name}.`);
              continue;
            }
            for (const src of data.sources) {
              usedNames.add(src.name.toLowerCase());
              created.push(src);
            }
            continue;
          }

          const alias = deriveAliasFromFileName(file.name, usedNames);
          const localPath = extractDroppedLocalPath(file);

          if (localPath) {
            const res = await apiFetch<DataSource & { message?: string; error?: string }>(
              '/sources',
              {
                method: 'POST',
                body: JSON.stringify({
                  workspace_id: workspaceId,
                  name: alias,
                  path: localPath,
                  source_type: 'local',
                  format,
                  read_only: isAttachedDBFormat(format) ? true : undefined,
                }),
              },
            );
            if (!res.ok || !res.data.id) {
              errors.push(res.data.error ?? res.data.message ?? `Failed to register ${file.name}.`);
              continue;
            }
            usedNames.add(res.data.name.toLowerCase());
            created.push(res.data);
            continue;
          }

          const formData = new FormData();
          formData.append('file', file);
          formData.append('workspace_id', String(workspaceId));
          formData.append('name', alias);
          formData.append('format', format);

          const res = await fetch('/sources/upload', {
            method: 'POST',
            headers: {
              Accept: 'application/json',
              'X-XSRF-TOKEN': getXsrfToken(),
            },
            credentials: 'same-origin',
            body: formData,
          });
          const data = (await res.json().catch(() => ({}))) as {
            source?: DataSource;
            sources?: DataSource[];
            error?: string;
            message?: string;
          };
          const uploaded = data.source ?? data.sources?.[0];
          if (!res.ok || !uploaded) {
            errors.push(data.error ?? data.message ?? `Failed to upload ${file.name}.`);
            continue;
          }
          usedNames.add(uploaded.name.toLowerCase());
          created.push(uploaded);
        } catch (err) {
          errors.push(err instanceof Error ? err.message : `Failed to process ${file.name}.`);
        }
      }

      setUploading(false);
      setStatusMessage(null);

      if (rejected.length > 0) {
        errors.push(`Skipped unsupported: ${rejected.join(', ')}`);
      }
      if (errors.length > 0) {
        callbacksRef.current.onError?.(errors.join(' '));
      }
      if (created.length === 0) return;

      callbacksRef.current.onSourcesCreated(created);

      const first = created[0];
      if (isAttachedDBFormat(first.format)) {
        callbacksRef.current.onAttachedDBCreated?.(first);
      } else {
        callbacksRef.current.onRunPreview(buildPreviewSQL(first.name));
        if (shouldTriggerSummarize(first.format, autoSummarizeRef.current)) {
          callbacksRef.current.onSummarizeSource(first);
        }
      }
    },
    [workspaceId],
  );

  useEffect(() => {
    function onDragEnter(e: DragEvent) {
      if (!hasDraggedFiles(e.dataTransfer)) return;
      e.preventDefault();
      dragDepthRef.current += 1;
      setIsDragging(true);
    }

    function onDragOver(e: DragEvent) {
      if (!hasDraggedFiles(e.dataTransfer)) return;
      e.preventDefault();
      if (e.dataTransfer) {
        e.dataTransfer.dropEffect = 'copy';
      }
    }

    function onDragLeave(e: DragEvent) {
      if (!hasDraggedFiles(e.dataTransfer)) return;
      e.preventDefault();
      dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
      if (dragDepthRef.current === 0) {
        setIsDragging(false);
      }
    }

    function onDrop(e: DragEvent) {
      if (!hasDraggedFiles(e.dataTransfer)) return;
      e.preventDefault();
      dragDepthRef.current = 0;
      setIsDragging(false);
      if (e.dataTransfer?.files && e.dataTransfer.files.length > 0) {
        void handleFilesDropped(e.dataTransfer.files);
      }
    }

    window.addEventListener('dragenter', onDragEnter);
    window.addEventListener('dragover', onDragOver);
    window.addEventListener('dragleave', onDragLeave);
    window.addEventListener('drop', onDrop);
    return () => {
      window.removeEventListener('dragenter', onDragEnter);
      window.removeEventListener('dragover', onDragOver);
      window.removeEventListener('dragleave', onDragLeave);
      window.removeEventListener('drop', onDrop);
    };
  }, [handleFilesDropped]);

  return {
    isDragging,
    uploading,
    statusMessage,
    autoSummarize,
    setAutoSummarize,
  };
}
