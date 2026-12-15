export type FrontendLogLevel = 'debug' | 'info' | 'warn' | 'error';

/**
 * Send browser-side diagnostics to the Go bridge so everything is written to
 * <dataDir>/ocrgui.log. Never throws; logging must not break the app.
 */
export function sendLog(level: FrontendLogLevel, source: string, message: unknown): void {
  try {
    const text = typeof message === 'string' ? message : JSON.stringify(message);
    void fetch('/api/log', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        level,
        source,
        message: String(text ?? '').slice(0, 1800),
      }),
    }).catch(() => undefined);
  } catch {
    // ignore
  }
}
