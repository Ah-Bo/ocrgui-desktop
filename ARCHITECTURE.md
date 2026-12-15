# Architecture

## Overview

This is a single-user desktop OCR application. The web UI comes from the
MiniCPM-OCR WebDemo; the backend was rewritten in Go and runs as a Wails v2
desktop application. OCR itself is performed by a cloud API, so there is no
local model, GPU, Python runtime or separate HTTP server process.

```
Windows / Linux desktop window (Wails WebView)
        |
        |  same-origin requests: /api/*, /v1/*, /health
        v
Go bridge handler (served by Wails AssetServer)
        |
        |  Authorization: Bearer <API key>
        v
ModelBest cloud OCR API
```

Wails serves both the frontend assets and the API through one `http.Handler`,
so the WebView has a stable origin and no port management is needed.

## Components

### `main.go`

- Creates the Wails application.
- Resolves the data directory:
  - if `config.json` exists next to the executable, use that directory (portable build);
  - otherwise use the per-user application data directory (installed build).
- Exposes native file dialogs to the frontend:
  - `SelectDocuments()` — images/PDFs, used by every upload entry.
  - `SelectZip()` — project archives, used by import.
- Binds those methods to `window.go.main.App` via Wails bindings.

### `internal/bridge`

`bridge.go` implements the HTTP contract expected by the frontend:

| Route | Purpose |
| --- | --- |
| `POST /api/document-parse/jobs` | Create an OCR job (base64 JSON or multipart) |
| `GET/DELETE /api/document-parse/jobs/{id}` | Poll / cancel a cloud job |
| `POST /api/kie` | Key-information extraction proxy |
| `/v1/*` | Generic pass-through to the cloud API |
| `GET /api/app/info`, `/health` | Diagnostics |
| `POST /api/log` | Receives browser-side error logs |

Requests are rewritten to the cloud API shape, the API key is injected, and
job responses are normalized so the frontend validators accept them. Browser
header keys are canonicalized because WebView2 supplies lower-case keys.

`history.go` contains the SQLite-backed project store:

- one row per project;
- `snapshot` JSON stores the original file (base64 data URL), Markdown result,
  layout blocks, rotation, source metadata, fields, and PDF page results;
- fields: `id`, `created_at`, `updated_at`, `name`, `display_name`, `mode`,
  `status`, `settings`, `sha256`, `file_size`, `task`;
- import/export: `history.json` (all projects) and `project.json` (one project).

`logger.go` writes a shared append-only log used by both Go and the browser.

SQLite uses the pure-Go driver `modernc.org/sqlite`, so cross-compiling from
Linux to Windows does not require cgo.

### `frontend/`

React + Vite application extracted from the MiniCPM-OCR WebDemo.

- `src/pages/playground/` — workspace, split panes, toolbar, sidebar and history.
- `src/api/map/request.ts` — API client that talks to the Go bridge.
- `src/api/map/nativeFile.ts` — wrapper around Wails native dialogs.
- `src/api/map/frontendLog.ts` — sends browser errors to `/api/log`.
- `src/theme-vars.css` — Gruvbox light/dark palettes.

The frontend stores only UI preferences in localStorage (theme, locale,
sidebar, API config). Project data is authoritative in SQLite.

## Data flow

1. User picks a file through the native dialog. The path and a data URL are
   returned to the renderer.
2. The renderer sends the file to `/api/document-parse/jobs` as base64 JSON.
3. Go rebuilds a multipart request and forwards it to the cloud API.
4. The renderer polls the job every 200 ms through the Go proxy.
5. Finished results are saved as a project in SQLite.
6. Opening a project reads the snapshot back; the embedded original is used
   for preview, so switching projects and restarting the app keep the image.

## Storage layout

Portable build (default when `config.json` is beside the exe):

```
<app dir>/
  MiniCPM-OCR.exe
  config.json       # API key / base URL / model, plaintext
  ocr.db            # projects and results
  ocr.db-wal, ocr.db-shm
  ocrgui.log
```

Installed build uses the per-user application data directory instead, so it
works from read-only locations such as `Program Files`.

## Security notes

- The API key is stored in plaintext by design; this is a local single-user tool.
- Exported archives contain results and original files, not the API key.
- Logs never record the full key.
- Binaries are unsigned; Windows may show a SmartScreen warning.

## Non-goals

- No multi-device sync.
- No offline recognition.
- No local model inference.
- Not intended as a maintained open-source project.
