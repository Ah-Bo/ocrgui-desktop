import { useTranslation } from 'react-i18next';
import { cn } from '@map/ui';
import type { SplitPane } from '../../hooks/useSplitPane';

/**
 * Column-split handle. A narrow screen is a top-bottom layout and has no horizontal split to drag, so the whole handle is hidden.
 *
 * Show a short centered hint only while interacting, and do not run it through the top toolbar; the transparent grab area does not add layout width.
 */
export function PaneDivider({ split }: { split: SplitPane }) {
  const { t } = useTranslation('playground');
  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={t('imageParseSplitter')}
      aria-valuenow={Math.round(split.ratio)}
      aria-valuemin={split.min}
      aria-valuemax={split.max}
      tabIndex={0}
      data-dragging={split.dragging}
      onPointerDown={split.onPointerDown}
      onPointerMove={split.onPointerMove}
      onPointerUp={split.onPointerUp}
      onPointerCancel={split.onPointerUp}
      onLostPointerCapture={split.onPointerUp}
      onKeyDown={split.onKeyDown}
      onDoubleClick={split.reset}
      className={cn(
        'group relative z-10 -mx-px hidden w-px shrink-0 touch-none select-none cursor-col-resize bg-border/80 shadow-[1px_0_0_hsl(var(--border)/0.5)] lg:block',
        // Keep the transparent grab area mostly on the result-pane side so it
        // never covers the original-image pane's scrollbar. The visible handle
        // below is a real child, so it stays draggable on both sides.
        'after:absolute after:inset-y-0 after:-left-0.5 after:-right-3 after:content-[""]',
        '[@media(pointer:coarse)]:after:-left-1 [@media(pointer:coarse)]:after:-right-[22px]',
        'focus-visible:outline-none',
      )}
    >
      <span
        aria-hidden="true"
        className="pointer-events-none absolute left-1/2 top-1/2 z-10 flex h-12 w-6 -translate-x-1/2 -translate-y-1/2 items-center justify-center gap-1 rounded-full border border-primary/40 bg-card/95 shadow-[0_2px_8px_hsl(var(--foreground)/0.15)] transition-colors group-hover:border-primary group-hover:bg-primary/10 group-data-[dragging=true]:border-primary group-data-[dragging=true]:bg-primary/20"
      >
        <span className="h-4 w-0.5 rounded bg-primary/70" />
        <span className="h-4 w-0.5 rounded bg-primary/70" />
      </span>
    </div>
  );
}
