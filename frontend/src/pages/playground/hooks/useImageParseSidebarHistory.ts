import { useCallback, useLayoutEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { confirm } from '@map/ui';
import type { PlaygroundSidebarHistory } from '../components/PlaygroundHistoryList';
import type { ImageParseHistoryEntry } from '../utils/imageParseHistory';
import {
  IMAGE_PARSE_SHARED_EXAMPLES,
  type ImageParseExampleType,
} from '../utils/imageParseExamples';
import type { UseImageParseHistoryResult } from './useImageParseHistory';
import { sendLog } from '@/api/map/frontendLog';
import { selectNativeZip } from '@/api/map/nativeFile';

interface ImageParseSidebarHistoryOptions {
  scope: string;
  attachmentId?: string;
  history: UseImageParseHistoryResult;
  onRestore: (entry: ImageParseHistoryEntry) => boolean;
  onNew: () => void;
  onSelectIntent?: () => void;
  onExample?: (type: ImageParseExampleType) => void;
  onChange?: (history: PlaygroundSidebarHistory | undefined) => void;
}

/** Group fixed shared examples and personal cloud history; load on demand when a record is opened, and isolate a stale selection response. */
export function useImageParseSidebarHistory(options: ImageParseSidebarHistoryOptions) {
  const { t } = useTranslation('playground');
  const { scope, attachmentId, history, onChange } = options;
  const current = useRef<ImageParseSidebarHistoryOptions | undefined>(options);
  const previousScope = useRef<string | undefined>(undefined);
  const request = useRef(0);
  const [pendingSessionId, setPendingSessionId] = useState<string>();
  /** Surface a failed restore instead of silently doing nothing when a row is clicked. */
  const [restoreError, setRestoreError] = useState<string>();
  const [selection, setSelection] = useState<{
    scope: string;
    id: string;
    attachmentId: string;
  }>();
  useLayoutEffect(() => {
    if (previousScope.current !== undefined && previousScope.current !== scope) {
      request.current++;
      setPendingSessionId(undefined);
      setRestoreError(undefined);
    }
    previousScope.current = scope;
  }, [scope]);
  useLayoutEffect(() => {
    current.current = options;
  });
  const onSelectSession = useCallback(async (id: string) => {
    const live = current.current;
    if (!live) return;
    const sequence = ++request.current;
    const example = IMAGE_PARSE_SHARED_EXAMPLES.find((item) => item.id === id);
    if (example) {
      setPendingSessionId(undefined);
      live.onSelectIntent?.();
      live.onExample?.(example.type);
      setSelection(undefined);
      return;
    }
    setPendingSessionId(id);
    setRestoreError(undefined);
    sendLog('debug', 'history', 'open entry ' + id);
    try {
      if (!live.history.items.some((item) => item.id === id)) {
        setRestoreError('imageParseHistoryInvalid');
        return;
      }
      live.onSelectIntent?.();
      const entry = await live.history.load(id);
      const latest = current.current;
      if (
        sequence !== request.current ||
        !latest ||
        latest.scope !== live.scope ||
        latest.attachmentId !== live.attachmentId
      )
        return;
      if (!entry) {
        sendLog('error', 'history', 'load returned null for ' + id);
        setRestoreError('imageParseHistoryInvalid');
        return;
      }
      if (!latest.onRestore(entry)) {
        sendLog('error', 'history', 'onRestore rejected snapshot: ' + JSON.stringify(entry.snapshot).slice(0, 800));
        setRestoreError('imageParseHistoryInvalid');
        return;
      }
      sendLog('info', 'history', 'restored ' + id);
      latest.history.setActiveEntry(entry);
      setSelection({ scope: latest.scope, id, attachmentId: entry.snapshot.attachment.id });
    } catch {
      if (sequence === request.current) setRestoreError('imageParseHistoryInvalid');
    } finally {
      if (sequence === request.current) setPendingSessionId(undefined);
    }
  }, []);
  const onNewChat = useCallback(() => {
    request.current++;
    setPendingSessionId(undefined);
    setRestoreError(undefined);
    current.current?.onNew();
    setSelection(undefined);
  }, []);

  const onExportHistory = useCallback(async () => {
    const response = await fetch('/api/history/export').catch(() => null);
    if (!response?.ok) {
      sendLog('error', 'history', 'export failed HTTP ' + response?.status);
      setRestoreError('imageParseHistoryStorageError');
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'ocrgui-history.zip';
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
  }, []);

  const onRenameProject = useCallback(async (id: string, currentName: string) => {
    const name = window.prompt('重命名工程', currentName);
    if (!name || !name.trim() || name.trim() === currentName) return;
    const response = await fetch(`/api/image-parse/history/${encodeURIComponent(id)}/rename`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: name.trim() }),
    }).catch(() => null);
    if (!response?.ok) {
      sendLog('error', 'history', 'rename failed HTTP ' + response?.status);
      return;
    }
    await current.current?.history.refresh();
  }, []);

  const onExportProject = useCallback(async (id: string) => {
    const response = await fetch(`/api/image-parse/history/${encodeURIComponent(id)}/export`).catch(() => null);
    if (!response?.ok) {
      sendLog('error', 'history', 'project export failed HTTP ' + response?.status);
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `project-${id}.zip`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
  }, []);

  const importZip = useCallback(async (dataUrl: string) => {
    const comma = dataUrl.indexOf(',');
    const data = comma >= 0 ? dataUrl.slice(comma + 1) : dataUrl;
    const response = await fetch('/api/history/import', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ data }),
    }).catch(() => null);
    if (!response?.ok) {
      sendLog('error', 'history', 'import failed HTTP ' + response?.status);
      setRestoreError('imageParseHistoryInvalid');
      return;
    }
    sendLog('info', 'history', 'import ok');
    setRestoreError(undefined);
    const latest = current.current;
    if (latest) {
      await latest.history.refresh();
      latest.onNew();
    }
    setSelection(undefined);
  }, []);

  const onImportHistory = useCallback(async () => {
    const selected = await selectNativeZip();
    if (selected?.length) await importZip(selected[0].dataUrl);
  }, [importZip]);
  const onDeleteSession = useCallback(
    async (id: string) => {
      const live = current.current;
      const entry = live?.history.items.find((item) => item.id === id);
      if (!live || !entry) return;
      const approved = await confirm({
        title: t('imageParseHistoryDeleteConfirmTitle'),
        description: t('imageParseHistoryDeleteConfirmDescription', {
          name: entry.name,
        }),
        confirmText: t('delete'),
        variant: 'destructive',
      });
      if (!approved || current.current?.scope !== live.scope) return;
      const removed = await live.history.remove(id);
      const latest = current.current;
      if (!removed || latest?.scope !== live.scope) return;
      if (latest.attachmentId === entry.attachmentId) {
        request.current++;
        setPendingSessionId(undefined);
        latest.onNew();
        setSelection(undefined);
      }
    },
    [t],
  );
  const selected = selection?.scope === scope && selection.attachmentId === attachmentId;
  const activeSessionId =
    IMAGE_PARSE_SHARED_EXAMPLES.find((item) => item.id === attachmentId)?.id ??
    (selected
      ? history.items.find((entry) => entry.id === selection.id)?.id
      : history.items.find((entry) => entry.attachmentId === attachmentId)?.id);
  useLayoutEffect(() => {
    onChange?.({
      sessions: [
        ...IMAGE_PARSE_SHARED_EXAMPLES.map((example) => ({
          id: example.id,
          title: t(example.label),
          category: 'example' as const,
        })),
        ...history.items.map((entry) => ({
          id: entry.id,
          title: entry.name,
          status: entry.status,
        })),
      ],
      activeSessionId,
      pendingSessionId,
      loading: history.loading,
      storageError: history.storageError,
      storageNotice: restoreError ?? history.storageNotice,
      hasMore: history.hasMore,
      loadingMore: history.loadingMore,
      onLoadMore: history.loadMore,
      onSelectSession,
      onDeleteSession,
      onNewChat,
      onExportHistory,
      onImportHistory,
      onRenameProject,
      onExportProject,
    });
  }, [
    activeSessionId,
    pendingSessionId,
    restoreError,
    history.items,
    history.loading,
    history.storageError,
    history.storageNotice,
    history.hasMore,
    history.loadingMore,
    history.loadMore,
    onChange,
    onDeleteSession,
    onNewChat,
    onExportHistory,
    onImportHistory,
    onRenameProject,
    onExportProject,
    onSelectSession,
    scope,
    t,
  ]);
  useLayoutEffect(
    () => () => {
      current.current = undefined;
      onChange?.(undefined);
    },
    [onChange],
  );
  return useCallback(() => {
    request.current++;
  }, []);
}
