package main

import (
	"context"
	"embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ocrgui/internal/bridge"
)

//go:embed all:frontend/dist
var assets embed.FS

// SelectedFile is returned to the renderer by the native file dialog.
type SelectedFile struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	DataURL string `json:"dataUrl"`
}

// App hosts methods bound to the frontend.
type App struct {
	ctx context.Context
	log *bridge.AppLogger
}

// SelectDocuments opens a native file dialog and returns the chosen files as
// data URLs plus their real absolute paths.
func (a *App) SelectDocuments() ([]SelectedFile, error) {
	a.log.Info("native-dialog", "SelectDocuments called")
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择图片或 PDF",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "图片与 PDF (*.png;*.jpg;*.jpeg;*.bmp;*.webp;*.tif;*.tiff;*.pdf)",
				Pattern:     "*.png;*.jpg;*.jpeg;*.bmp;*.webp;*.tif;*.tiff;*.pdf",
			},
		},
	})
	if err != nil || path == "" {
		a.log.Warn("native-dialog", "SelectDocuments cancelled: err=%v", err)
		return nil, nil
	}
	a.log.Info("native-dialog", "selected %s", path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	mimeType := mime.TypeByExtension(filepath.Ext(path))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return []SelectedFile{{
		Name:    filepath.Base(path),
		Path:    path,
		DataURL: fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(data)),
	}}, nil
}

// SelectZip opens a native dialog restricted to project zip archives.
func (a *App) SelectZip() ([]SelectedFile, error) {
	a.log.Info("native-dialog", "SelectZip called")
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择工程 zip 文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "工程压缩包 (*.zip)", Pattern: "*.zip"},
		},
	})
	if err != nil || path == "" {
		a.log.Warn("native-dialog", "SelectZip cancelled: err=%v", err)
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	mimeType := mime.TypeByExtension(filepath.Ext(path))
	if mimeType == "" {
		mimeType = "application/zip"
	}
	return []SelectedFile{{
		Name:    filepath.Base(path),
		Path:    path,
		DataURL: fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(data)),
	}}, nil
}

func dataDir() string {
	for i, arg := range os.Args {
		if strings.HasPrefix(arg, "--data-dir=") {
			return strings.TrimPrefix(arg, "--data-dir=")
		}
		if arg == "--data-dir" && i+1 < len(os.Args) {
			return os.Args[i+1]
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	exeDir := filepath.Dir(exe)
	// Portable builds keep config.json beside the exe; use that folder.
	// Installed builds live under Program Files, which is not writable, so
	// fall back to the per-user AppData directory.
	if _, err := os.Stat(filepath.Join(exeDir, "config.json")); err == nil {
		return exeDir
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "ocrgui")
	}
	return exeDir
}

func main() {
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	static, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	handler, err := bridge.NewHandler(dir, static)
	if err != nil {
		log.Fatal(err)
	}
	app := &App{log: handler.Logger()}
	err = wails.Run(&options.App{
		Title:  "OCR GUI Wails Spike",
		Width:  1440,
		Height: 900,
		// One handler serves both the UI and /api/*, so the webview has a
		// stable origin and no separate port is required.
		AssetServer: &assetserver.Options{Handler: handler},
		OnStartup: func(ctx context.Context) {
			app.ctx = ctx
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
