import { useState } from 'react';
import { Settings2 } from 'lucide-react';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  Label,
  Tooltip,
  TooltipContent,
  TooltipTrigger,
  cn,
} from '@map/ui';
import { useTranslation } from 'react-i18next';
import {
  apiRequestHeaders,
  clearApiConfig,
  loadApiConfig,
  saveApiConfig,
  type ApiConfig,
} from '@/api/map/apiConfig';

interface ApiConfigButtonProps {
  variant?: 'icon' | 'text';
  className?: string;
}

/** Toolbar entry + its settings dialog for the ModelBest cloud API credentials. */
export function ApiConfigButton({ variant = 'icon', className }: ApiConfigButtonProps) {
  const [open, setOpen] = useState(false);
  const { t } = useTranslation('shell');
  const label = t('apiConfig.button');

  return (
    <>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size={variant === 'icon' ? 'icon' : 'sm'}
            aria-label={label}
            onClick={() => setOpen(true)}
            className={cn(
              'h-11 w-11 sm:h-8 sm:w-8',
              variant === 'text' && 'h-11 w-auto px-2.5 sm:h-8',
              className,
            )}
          >
            <Settings2 className="size-4" aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{label}</TooltipContent>
      </Tooltip>
      <ApiConfigDialog open={open} onOpenChange={setOpen} />
    </>
  );
}

function ApiConfigDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation('shell');
  const [config, setConfig] = useState<ApiConfig>(() => loadApiConfig());
  const [status, setStatus] = useState('');
  const [testing, setTesting] = useState(false);

  function update(patch: Partial<ApiConfig>) {
    setConfig((current) => ({ ...current, ...patch }));
    setStatus('');
  }

  function handleSave() {
    saveApiConfig(config);
    setStatus(t('apiConfig.saved'));
  }

  function handleReset() {
    clearApiConfig();
    setConfig(loadApiConfig());
    setStatus(t('apiConfig.cleared'));
  }

  async function handleTest() {
    setTesting(true);
    setStatus('');
    try {
      const response = await fetch('/v1/models', { headers: apiRequestHeaders(config) });
      if (response.ok) {
        setStatus(t('apiConfig.testOk'));
      } else if (response.status >= 500) {
        // The Vite proxy returns 500 when the local bridge on :8966 is down.
        setStatus(t('apiConfig.testBackendDown'));
      } else {
        const data = (await response.json().catch(() => null)) as { error?: unknown } | null;
        const detail =
          typeof data?.error === 'string'
            ? data.error
            : data?.error && typeof data.error === 'object' && 'message' in data.error
              ? String((data.error as { message?: unknown }).message ?? '')
              : '';
        setStatus(detail || t('apiConfig.testFail', { status: response.status }));
      }
    } catch {
      setStatus(t('apiConfig.testError'));
    } finally {
      setTesting(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md" onClose={() => onOpenChange(false)}>
        <DialogHeader>
          <DialogTitle>{t('apiConfig.title')}</DialogTitle>
          <DialogDescription>{t('apiConfig.description')}</DialogDescription>
        </DialogHeader>

        <div className="flex flex-col gap-4 px-1 py-2">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="ocrgui-api-key">{t('apiConfig.apiKey')}</Label>
            <Input
              id="ocrgui-api-key"
              type="password"
              autoComplete="off"
              value={config.apiKey}
              placeholder="sk-..."
              onChange={(event) => update({ apiKey: event.target.value })}
            />
            <p className="text-xs text-muted-foreground">{t('apiConfig.apiKeyHint')}</p>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="ocrgui-base-url">{t('apiConfig.baseUrl')}</Label>
            <Input
              id="ocrgui-base-url"
              type="url"
              value={config.baseUrl}
              placeholder="https://api.modelbest.cn"
              onChange={(event) => update({ baseUrl: event.target.value })}
            />
            <p className="text-xs text-muted-foreground">{t('apiConfig.baseUrlHint')}</p>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="ocrgui-model">{t('apiConfig.model')}</Label>
            <Input
              id="ocrgui-model"
              value={config.model}
              placeholder="MiniCPM-OCR-1.0"
              onChange={(event) => update({ model: event.target.value })}
            />
            <p className="text-xs text-muted-foreground">{t('apiConfig.modelHint')}</p>
          </div>

          {status && (
            <p role="status" className="text-xs text-primary">
              {status}
            </p>
          )}
        </div>

        <DialogFooter className="flex-wrap gap-2">
          <Button variant="ghost" onClick={handleReset}>
            {t('apiConfig.reset')}
          </Button>
          <Button variant="ghost" onClick={handleTest} disabled={testing}>
            {testing ? t('apiConfig.testing') : t('apiConfig.test')}
          </Button>
          <Button onClick={handleSave}>{t('apiConfig.save')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
