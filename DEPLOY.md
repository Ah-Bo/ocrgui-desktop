# Build and deployment

## Requirements

- Go 1.21+
- Node.js with the frontend dependencies already installed under `frontend/node_modules`
- Wails CLI v2 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`)
- China mirrors are preferred: `GOPROXY=https://goproxy.cn,direct`, npm registry `https://registry.npmmirror.com/`

## Build

From the repository root (`<repo>` below):

```bash
cd <repo>/frontend
node node_modules/vite/bin/vite.js build
cd <repo>

export PATH="$PATH:$(go env GOPATH)/bin"
GOPROXY=https://goproxy.cn,direct GOSUMDB=off CGO_ENABLED=0 \
  wails build -platform windows/amd64 -s -webview2 embed -clean
```

Output: `<repo>/build/bin/MiniCPM-OCR.exe`

If a custom icon is used, place a square PNG at `<repo>/build/appicon.png`.
Delete `<repo>/build/windows/icon.ico` before rebuilding so Wails regenerates it.

## Portable deployment

Copy these files into a user-writable folder:

```
MiniCPM-OCR.exe
config.json        # copy from config.example.json and fill in the API key
```

The app stores `ocr.db` and `ocrgui.log` next to the exe when `config.json` is
present. To uninstall, delete that folder.

## Installed deployment (NSIS)

Linux cannot generate the NSIS installer directly without `makensis`. The Wails
build still generates the NSIS project and the WebView2 bootstrapper.

To build the installer on Windows:

1. Install NSIS.
2. Copy the generated `build/windows/installer/`, `build/windows/icon.ico`,
   `build/bin/MiniCPM-OCR.exe` and `build/nsis-source.zip` to a local folder,
   or extract `nsis-source.zip`.
3. Run `build-installer.bat` (or run `makensis` manually).
   NSIS resolves file paths relative to the `.nsi` script, so the binary must be
   passed as `..\..\bin\MiniCPM-OCR.exe`.

The generated installer is written to `bin/MiniCPM-OCR-amd64-installer.exe`.

An installed build has no `config.json` beside the exe, so data goes to the
per-user application data directory. This keeps `Program Files` read-only and
makes uninstall clean: the uninstaller removes program files, user data remains.

## Notes

- The binary is unsigned; code signing requires a certificate and Windows tooling.
- Do not commit `config.json`, `ocr.db`, logs, `node_modules` or build outputs.
