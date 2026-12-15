# MiniCPM-OCR Desktop

**This project is vibe-coded.** It is a personal backup, not a seriously
maintained open-source project.

The web UI is used directly from the MiniCPM-OCR `webdemo` (extracted and
lightly modified). The desktop shell and backend were written in Go with Wails
v2. Recognition calls the ModelBest cloud API; no local model is required.

- Architecture: [ARCHITECTURE.md](ARCHITECTURE.md)
- Build and deployment: [DEPLOY.md](DEPLOY.md)

Build from source:

```bash
cd frontend
node node_modules/vite/bin/vite.js build
cd ..
GOPROXY=https://goproxy.cn,direct CGO_ENABLED=0 \
  wails build -platform windows/amd64 -s -webview2 embed
```

Copy `config.example.json` to `config.json` and set your API key before building.
