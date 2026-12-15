/**
 * Local cloud-API settings for this standalone OCR app.
 *
 * The original WebDemo keeps its key in the backend environment. Here the key
 * is entered in the UI and kept in this browser's localStorage; each request
 * sends it to our local bridge with X-ModelBest-* headers. Empty fields mean
 * "use the server-side .env value", so the old deployment style still works.
 *
 * NOTE: this is a single-user local tool. Never put a production key in a
 * publicly served build — localStorage is readable by any script on the page.
 */

export interface ApiConfig {
  /** ModelBest API key. Empty = use MODELBEST_API_KEY on the server. */
  apiKey: string;
  /** API root without /v1, e.g. https://api.modelbest.cn. Empty = server default. */
  baseUrl: string;
  /** Document-parse model id. Empty = server default (MiniCPM-OCR-1.0). */
  model: string;
}

const STORAGE_KEY = 'ocrgui-api-config';

const EMPTY: ApiConfig = { apiKey: '', baseUrl: '', model: '' };

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

/** Strip trailing slashes and a trailing /v1 so the bridge can append /v1/... itself. */
function normalizeBaseUrl(value: string): string {
  let url = value.trim().replace(/\/+$/, '');
  if (url.endsWith('/v1')) url = url.slice(0, -3).replace(/\/+$/, '');
  return url;
}

/** Read the saved config; returns all-empty fields when nothing is stored. */
export function loadApiConfig(): ApiConfig {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return { ...EMPTY };
    const parsed = JSON.parse(raw) as Partial<ApiConfig>;
    return {
      apiKey: text(parsed.apiKey),
      baseUrl: normalizeBaseUrl(text(parsed.baseUrl)),
      model: text(parsed.model),
    };
  } catch {
    return { ...EMPTY };
  }
}

/** Save the config in this browser. */
export function saveApiConfig(config: ApiConfig): void {
  const next: ApiConfig = {
    apiKey: text(config.apiKey),
    baseUrl: normalizeBaseUrl(config.baseUrl),
    model: text(config.model),
  };
  localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
}

/** Remove the saved config, falling back to the server environment again. */
export function clearApiConfig(): void {
  localStorage.removeItem(STORAGE_KEY);
}

/**
 * Headers added to every bridge request. A blank field is omitted so the
 * backend keeps using its own environment value for that setting.
 */
export function apiRequestHeaders(config: ApiConfig = loadApiConfig()): Record<string, string> {
  const headers: Record<string, string> = {};
  if (config.apiKey) headers['X-ModelBest-Api-Key'] = config.apiKey;
  if (config.baseUrl) headers['X-ModelBest-Base-Url'] = config.baseUrl;
  if (config.model) headers['X-ModelBest-Model'] = config.model;
  return headers;
}
