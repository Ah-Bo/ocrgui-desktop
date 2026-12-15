/**
 * Left sidebar of the experience center.
 *
 * Purpose: "back + collapse" at the top; the "model experiences" group is shown dynamically from the models visible to the current user; the history list at the bottom uses the data and actions for the current experience.
 */

import { Download, FilePlus2, Upload } from 'lucide-react';
import { Button, cn } from '@map/ui';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { isDocumentExperience, type ExperienceKey } from '../utils/experienceRoute';
import {
  PlaygroundHistoryList,
  type PlaygroundSidebarHistory,
  type SidebarSession,
} from './PlaygroundHistoryList';

export type { ExperienceKey, SidebarSession };

interface PlaygroundSidebarProps {
  collapsed: boolean;
  onToggle: () => void;
  /** Currently active item in model experiences */
  activeExperience: ExperienceKey;
  onSelectExperience: (key: ExperienceKey) => void;
  /** Recent conversations */
  sessions: SidebarSession[];
  activeSessionId?: string;
  onSelectSession: (id: string) => void;
  onDeleteSession: (id: string) => void;
  onNewChat: () => void;
  /** Whether the current user has a speech-synthesis model (otherwise do not render that entry) */
  hasTtsModels?: boolean;
  /** Whether the current user has a realtime audio-video model (otherwise do not render that entry) */
  hasRealtimeModels?: boolean;
  /** Whether the current user has a document-parse model (otherwise do not render that entry) */
  hasImageParseModels?: boolean;
  /** Whether more history can be loaded */
  hasMore?: boolean;
  /** Loading more */
  loadingMore?: boolean;
  /** Explicitly load the next page */
  onLoadMore?: () => void;
  /** OCR cloud personal history; the body is read on demand by the OCR workspace. */
  imageParseHistory?: PlaygroundSidebarHistory;
}

/**
 * Left sidebar.
 */
export function PlaygroundSidebar({
  collapsed,
  onToggle,
  activeExperience,
  sessions,
  activeSessionId,
  onSelectSession,
  onDeleteSession,
  onNewChat,
  hasMore,
  loadingMore,
  onLoadMore,
  imageParseHistory,
}: PlaygroundSidebarProps) {
  const navigate = useNavigate();
  const { t } = useTranslation('playground');
  const documentSessions =
    imageParseHistory?.sessions.filter((session) => session.category !== 'example') ?? [];

  return (
    <aside
      className={`flex h-full shrink-0 flex-col border-r border-border/80 bg-card shadow-[1px_0_0_hsl(var(--border)/0.4)] transition-[width] duration-200 ${
        collapsed ? 'w-16' : 'w-60'
      }`}
    >
      {/* Top: back + collapse */}
      <div
        className={cn(
          'flex shrink-0 items-center',
          collapsed ? 'h-auto flex-col gap-1 px-2 py-2' : 'h-14 justify-between px-3',
        )}
      >
        <button
          type="button"
          onClick={() => navigate('/playground/document-parse')}
          title={t('title')}
          className={cn(
            'flex items-center gap-1.5 rounded-lg text-sm font-semibold text-foreground transition-colors hover:bg-muted/60',
            collapsed ? 'justify-center px-1 py-1' : 'px-2 py-1.5',
          )}
        >
          <span className={collapsed ? 'text-xs' : undefined}>{collapsed ? 'OCR' : t('title')}</span>
        </button>
        <button
          type="button"
          onClick={onToggle}
          title={collapsed ? t('expandSidebar') : t('collapseSidebar')}
          className="flex h-7 w-7 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground"
        >
          <svg
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <rect x="3" y="3" width="18" height="18" rx="2" />
            <line x1="9" y1="3" x2="9" y2="21" />
          </svg>
        </button>
      </div>

      <div className="flex min-h-0 flex-1 flex-col">
        <div className={cn('flex shrink-0 flex-col gap-1 px-2', collapsed && 'items-center')}>
          {[
            {
              key: 'new',
              icon: FilePlus2,
              label: t('imageParseNewDocument'),
              onClick: imageParseHistory?.onNewChat ?? onNewChat,
            },
            {
              key: 'import',
              icon: Download,
              label: t('imageParseHistoryImport'),
              onClick: imageParseHistory?.onImportHistory,
            },
            {
              key: 'export',
              icon: Upload,
              label: t('imageParseHistoryExport'),
              onClick: imageParseHistory?.onExportHistory,
            },
          ].map((action) => (
            <Button
              key={action.key}
              type="button"
              variant="ghost"
              disabled={!action.onClick}
              onClick={action.onClick}
              title={collapsed ? action.label : undefined}
              className={cn(
                'h-11 w-full items-center gap-2.5 rounded-lg border border-border/60 bg-muted/30 px-3 text-sm font-medium text-foreground transition-colors hover:border-primary/40 hover:bg-primary/10 hover:text-primary disabled:cursor-not-allowed disabled:opacity-40',
                collapsed && 'w-11 justify-center px-0',
              )}
            >
              <action.icon className="size-4 shrink-0" aria-hidden="true" />
              {!collapsed && <span className="truncate">{action.label}</span>}
            </Button>
          ))}
        </div>

        {!collapsed && activeExperience === 'language' && (
          <PlaygroundHistoryList
            kind="language"
            sessions={sessions}
            activeSessionId={activeSessionId}
            onSelectSession={onSelectSession}
            onDeleteSession={onDeleteSession}
            onNewChat={onNewChat}
            hasMore={hasMore}
            loadingMore={loadingMore}
            onLoadMore={onLoadMore}
          />
        )}
        {!collapsed && isDocumentExperience(activeExperience) && imageParseHistory ? (
          <div data-history-scroll="" className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
            <PlaygroundHistoryList
              kind="image-parse"
              {...imageParseHistory}
              scrollMode="parent"
              sessions={documentSessions}
              hasCachedSessions={documentSessions.length > 0}
            />
          </div>
        ) : null}
      </div>
    </aside>
  );
}

/* —— Inline icons (keep the same thin-line style as the portal, and avoid a new dependency) —— */
function IconText() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M4 7V4h16v3M9 20h6M12 4v16" />
    </svg>
  );
}
function IconWave() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M4 10v4M8 6v12M12 3v18M16 7v10M20 10v4" />
    </svg>
  );
}
