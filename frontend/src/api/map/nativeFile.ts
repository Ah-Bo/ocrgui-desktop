export interface NativeFileSelection {
  name: string;
  path: string;
  dataUrl: string;
}

type WailsApp = {
  SelectDocuments?: () => Promise<NativeFileSelection[] | null>;
  SelectZip?: () => Promise<NativeFileSelection[] | null>;
};

/**
 * Use the Wails native file dialog instead of <input type="file">. Returns
 * null when the binding is unavailable (e.g. running the plain Vite dev app),
 * so callers can fall back to the browser picker.
 */
let inFlight: Promise<NativeFileSelection[] | null> | null = null;

/** Native dialog restricted to .zip project archives. */
export async function selectNativeZip(): Promise<NativeFileSelection[] | null> {
  const app = (
    window as unknown as { go?: { main?: { App?: WailsApp } } }
  ).go?.main?.App;
  if (!app?.SelectZip) return null;
  try {
    return (await app.SelectZip()) ?? null;
  } catch {
    return null;
  }
}

export async function selectNativeFiles(): Promise<NativeFileSelection[] | null> {
  // A single click can reach us through more than one React handler. Reuse the
  // in-flight promise so the native dialog is only opened once per gesture.
  if (inFlight) return inFlight;
  inFlight = (async () => {
    const app = (
      window as unknown as { go?: { main?: { App?: WailsApp } } }
    ).go?.main?.App;
    if (!app?.SelectDocuments) return null;
    try {
      return (await app.SelectDocuments()) ?? null;
    } catch {
      return null;
    }
  })();
  try {
    return await inFlight;
  } finally {
    inFlight = null;
  }
}

/** Convert native dialog results into File objects, keeping the real path. */
export async function nativeFilesToFileList(items: NativeFileSelection[]): Promise<FileList> {
  const transfer = new DataTransfer();
  for (const item of items) {
    let blob: Blob;
    try {
      const response = await fetch(item.dataUrl);
      blob = await response.blob();
    } catch {
      continue;
    }
    const file = new File([blob], item.name, { type: blob.type || undefined });
    Object.defineProperty(file, 'path', { value: item.path, enumerable: true });
    transfer.items.add(file);
  }
  return transfer.files;
}
