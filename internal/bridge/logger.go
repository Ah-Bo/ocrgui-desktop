package bridge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// AppLogger is a small append-only file logger shared by Go and the browser.
type AppLogger struct {
	mu   sync.Mutex
	file *os.File
	path string
}

// NewAppLogger opens <dataDir>/ocrgui.log.
func NewAppLogger(path string) (*AppLogger, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	logger := &AppLogger{file: file, path: path}
	logger.Log("info", "bridge", "log started at %s", path)
	return logger, nil
}

// Log writes one line. Long messages are truncated to keep the log readable.
func (l *AppLogger) Log(level, source, format string, args ...interface{}) {
	if l == nil || l.file == nil {
		return
	}
	message := fmt.Sprintf(format, args...)
	message = strings.ReplaceAll(message, "\r", " ")
	message = strings.ReplaceAll(message, "\n", " ")
	if len(message) > 2000 {
		message = message[:2000] + "...(truncated)"
	}
	level = strings.ToUpper(level)
	if level != "DEBUG" && level != "INFO" && level != "WARN" && level != "ERROR" {
		level = "INFO"
	}
	line := fmt.Sprintf("%s [%-5s] [%s] %s\n", time.Now().Format("2006-01-02 15:04:05.000"), level, source, message)
	l.mu.Lock()
	_, _ = l.file.WriteString(line)
	l.mu.Unlock()
}

// Debug/Info/Warn/Error are convenience wrappers.
func (l *AppLogger) Debug(source, format string, args ...interface{}) {
	l.Log("debug", source, format, args...)
}
func (l *AppLogger) Info(source, format string, args ...interface{}) {
	l.Log("info", source, format, args...)
}
func (l *AppLogger) Warn(source, format string, args ...interface{}) {
	l.Log("warn", source, format, args...)
}
func (l *AppLogger) Error(source, format string, args ...interface{}) {
	l.Log("error", source, format, args...)
}

// Close closes the log file.
func (l *AppLogger) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	return l.file.Close()
}

// handleClientLog receives browser-side errors so everything lands in one file.
func (h *Handler) handleClientLog(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Level   string `json:"level"`
		Source  string `json:"source"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeJSON(w, 400, map[string]string{"error": "invalid log body"})
		return
	}
	source := body.Source
	if source == "" {
		source = "web"
	}
	h.log.Log(body.Level, "web:"+source, "%s", body.Message)
	h.writeJSON(w, 200, map[string]bool{"ok": true})
}
