import { Moon, Sun } from 'lucide-react';
import { Button, Tooltip, TooltipContent, TooltipTrigger, cn } from '@map/ui';
import { useTranslation } from 'react-i18next';
import { useAppStore } from '@map/store';

interface ThemeToggleProps {
  variant?: 'icon' | 'text';
  className?: string;
}

/**
 * Light / dark toggle. Dark mode uses the Gruvbox palette defined in
 * src/theme-vars.css; the choice is persisted by the app store so it survives
 * a reload and is applied before the first paint by useThemeSync.
 */
export function ThemeToggle({ variant = 'icon', className }: ThemeToggleProps) {
  const theme = useAppStore((state) => state.theme);
  const setTheme = useAppStore((state) => state.setTheme);
  const { t } = useTranslation('shell');
  const isDark = theme === 'dark';
  const label = t(isDark ? 'theme.switchToLight' : 'theme.switchToDark');

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size={variant === 'icon' ? 'icon' : 'sm'}
          aria-label={label}
          aria-pressed={isDark}
          onClick={() => setTheme(isDark ? 'light' : 'dark')}
          className={cn(
            'h-11 w-11 sm:h-8 sm:w-8',
            variant === 'text' && 'h-11 w-auto px-2.5 sm:h-8',
            className,
          )}
        >
          {isDark ? (
            <Sun className="size-4" aria-hidden="true" />
          ) : (
            <Moon className="size-4" aria-hidden="true" />
          )}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
