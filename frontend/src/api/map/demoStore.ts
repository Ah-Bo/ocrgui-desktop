/** Local file metadata for the login-free demo; kept only in the current page session and not uploaded remotely. */
const uploads = new Map<string, File>();

/**
 * Data URLs for uploaded files. History restore needs a URL that survives a
 * reload and passes the attachment validator (blob: URLs are rejected there).
 * Kept in memory first and mirrored into localStorage when it fits; large
 * files simply fall back to the in-memory copy.
 */
const dataUrls = new Map<string, string>();
const PERSIST_KEY = 'ocrgui-demo-files';

function persistedUrls(): Record<string, string> {
  try {
    const raw = localStorage.getItem(PERSIST_KEY);
    if (!raw) return {};
    const parsed: unknown = JSON.parse(raw);
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, string>)
      : {};
  } catch {
    return {};
  }
}

function fileToDataUrl(file: File): Promise<string> {
  return new Promise((resolve) => {
    const reader = new FileReader();
    reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : '');
    reader.onerror = () => resolve('');
    reader.readAsDataURL(file);
  });
}

/** A public http page is not a secure context, so crypto.randomUUID throws. Use an id that works on that page instead. */
function demoFileId(): string {
  const cryptoApi = globalThis.crypto;
  if (cryptoApi && typeof cryptoApi.randomUUID === 'function') {
    try {
      return `demo-${cryptoApi.randomUUID()}`;
    } catch {
      // A non-secure context throws, and execution falls through to the fallback id below.
    }
  }
  const bytes = new Uint8Array(8);
  if (cryptoApi && typeof cryptoApi.getRandomValues === 'function') cryptoApi.getRandomValues(bytes);
  else for (let index = 0; index < bytes.length; index += 1) bytes[index] = Math.floor(Math.random() * 256);
  return `demo-${Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')}`;
}

export async function rememberDemoUpload(file: File): Promise<string> {
  const fileId = demoFileId();
  uploads.set(fileId, file);
  try {
    const dataUrl = await fileToDataUrl(file);
    if (dataUrl) {
      dataUrls.set(fileId, dataUrl);
      try {
        localStorage.setItem(PERSIST_KEY, JSON.stringify({ ...persistedUrls(), [fileId]: dataUrl }));
      } catch {
        // Quota exceeded: the in-memory copy still works until a reload.
      }
    }
  } catch {
    // A file that cannot be read as a data URL still works for recognition.
  }
  return fileId;
}

export function getDemoUpload(fileId?: string): File | undefined {
  return fileId ? uploads.get(fileId) : undefined;
}

/**
 * Return a restorable URL for a demo file. Prefer a data URL: the history
 * validator accepts data:image/... and data:application/pdf;base64,..., while
 * blob: URLs are rejected when opening a saved record.
 */
export function linkDemoUpload(fileId: string): string {
  const cached = dataUrls.get(fileId) ?? persistedUrls()[fileId];
  if (cached) return cached;
  const file = uploads.get(fileId);
  if (!file) throw new Error('imageParseHistoryInvalid');
  return URL.createObjectURL(file);
}
