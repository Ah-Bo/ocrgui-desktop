// Package bridge provides the same HTTP contract as backend/server.py, but in
// pure Go. It is served by Wails' AssetServer, so the UI and the API share one
// origin and no extra TCP port is needed.
package bridge

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config is read from <dataDir>/config.json. Environment variables override it.
type Config struct {
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
}

// Handler serves both the built frontend and the cloud-API bridge.
type Handler struct {
	cfg     Config
	static  fs.FS
	dataDir string
	client  *http.Client
	store   *HistoryStore
	log     *AppLogger
}

// NewHandler loads configuration and returns the combined handler.
func NewHandler(dataDir string, static fs.FS) (*Handler, error) {
	cfg := Config{BaseURL: "https://api.modelbest.cn", Model: "MiniCPM-OCR-1.0"}
	if raw, err := os.ReadFile(filepath.Join(dataDir, "config.json")); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.modelbest.cn"
	}
	if cfg.Model == "" {
		cfg.Model = "MiniCPM-OCR-1.0"
	}
	if v := os.Getenv("MODELBEST_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if v := os.Getenv("MODELBEST_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := os.Getenv("MODELBEST_MODEL"); v != "" {
		cfg.Model = v
	}
	logger, err := NewAppLogger(filepath.Join(dataDir, "ocrgui.log"))
	if err != nil {
		return nil, err
	}
	store, err := OpenHistory(filepath.Join(dataDir, "ocr.db"))
	if err != nil {
		logger.Close()
		return nil, err
	}
	logger.Info("bridge", "config loaded: base=%s model=%s apiKeySet=%v dataDir=%s", cfg.BaseURL, cfg.Model, cfg.APIKey != "", dataDir)
	return &Handler{
		cfg:     cfg,
		static:  static,
		dataDir: dataDir,
		client:  &http.Client{Timeout: 300 * time.Second},
		store:   store,
		log:     logger,
	}, nil
}

// Logger exposes the shared logger to the Wails app for native-dialog tracing.
func (h *Handler) Logger() *AppLogger { return h.log }

func headerOr(r *http.Request, name, fallback string) string {
	if v := strings.TrimSpace(r.Header.Get(name)); v != "" {
		return v
	}
	return fallback
}

func (h *Handler) settings(r *http.Request) (apiKey, baseURL, model string) {
	return headerOr(r, "X-ModelBest-Api-Key", h.cfg.APIKey),
		strings.TrimRight(headerOr(r, "X-ModelBest-Base-Url", h.cfg.BaseURL), "/"),
		headerOr(r, "X-ModelBest-Model", h.cfg.Model)
}

func (h *Handler) callCloud(r *http.Request, method, path string, body io.Reader, contentType string) (int, []byte, string) {
	apiKey, baseURL, _ := h.settings(r)
	if apiKey == "" {
		h.log.Error("cloud", "%s %s failed: no API key", method, path)
		return 500, []byte(`{"error":"未配置 API Key：请编辑 config.json 或在页面「API 配置」中填写"}`), "application/json"
	}
	req, err := http.NewRequestWithContext(r.Context(), method, baseURL+path, body)
	if err != nil {
		h.log.Error("cloud", "%s %s request error: %v", method, path, err)
		return 500, []byte(`{"error":"` + err.Error() + `"}`), "application/json"
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		h.log.Error("cloud", "%s %s transport error: %v", method, path, err)
		return 502, []byte(`{"error":"无法连接云端 OCR 服务: ` + err.Error() + `"}`), "application/json"
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	if resp.StatusCode >= 400 {
		snippet := string(raw)
		if len(snippet) > 600 {
			snippet = snippet[:600]
		}
		h.log.Error("cloud", "%s %s -> %d body=%s", method, path, resp.StatusCode, snippet)
	} else {
		h.log.Debug("cloud", "%s %s -> %d (%d bytes)", method, path, resp.StatusCode, len(raw))
	}
	return resp.StatusCode, raw, ct
}

var statusMap = map[string]string{
	"running": "Running", "success": "Success", "succeeded": "Success",
	"failed": "Failed", "cancelled": "Cancelled", "canceled": "Cancelled",
}

// normalizeJob keeps the job response compatible with the frontend validator.
func normalizeJob(raw []byte) []byte {
	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return raw
	}
	if _, hasError := obj["error"]; hasError {
		return raw
	}
	if value, ok := obj["status"].(string); ok {
		if mapped, found := statusMap[strings.ToLower(value)]; found {
			obj["status"] = mapped
		}
	}
	for _, key := range []string{"pages_done", "pages_total"} {
		if value, ok := obj[key].(string); ok {
			if number, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
				obj[key] = number
			}
		}
	}
	if _, ok := obj["pages"].([]interface{}); !ok {
		obj["pages"] = []interface{}{}
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *Handler) writeRaw(w http.ResponseWriter, status int, body []byte, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (h *Handler) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	_, _, model := h.settings(r)

	var filename string
	var fileData []byte
	fields := map[string]string{}

	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		// Preferred path in the desktop app: WebView2 may deliver an empty
		// multipart file body, so the browser sends base64 JSON instead.
		var payload struct {
			Image     string `json:"image"`
			Name      string `json:"name"`
			Upright   string `json:"upright"`
			PageIndex string `json:"page_index"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "请求体不是合法 JSON"})
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(payload.Image)
		if err != nil || len(decoded) == 0 {
			h.writeJSON(w, 400, map[string]string{"error": "image 字段不是有效 base64"})
			return
		}
		fileData = decoded
		filename = payload.Name
		fields["upright"] = payload.Upright
		if payload.PageIndex != "" {
			fields["page_index"] = payload.PageIndex
		}
	} else {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "需要 multipart/form-data 或 application/json"})
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "缺少 file 字段"})
			return
		}
		defer file.Close()
		filename = header.Filename
		fileData, err = io.ReadAll(file)
		if err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "读取文件失败"})
			return
		}
		for key, values := range r.MultipartForm.Value {
			if key == "model" || key == "recognize_seal" {
				continue
			}
			if len(values) > 0 {
				fields[key] = values[0]
			}
		}
	}
	if filename == "" {
		filename = "document"
	}
	h.log.Debug("cloud", "upload file=%q size=%d", filename, len(fileData))

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	_, _ = part.Write(fileData)
	fieldNames := make([]string, 0, len(fields)+2)
	for key, value := range fields {
		_ = writer.WriteField(key, value)
		fieldNames = append(fieldNames, key)
	}
	_ = writer.WriteField("model", model)
	_ = writer.WriteField("recognize_seal", "true")
	_ = writer.Close()
	fieldNames = append(fieldNames, "model", "recognize_seal")
	h.log.Debug("cloud", "job fields: %v model=%s", fieldNames, model)

	status, body, ct := h.callCloud(r, http.MethodPost, "/v1/document-parse/jobs", &buf, writer.FormDataContentType())
	if status < 400 {
		body = normalizeJob(body)
	}
	h.writeRaw(w, status, body, ct)
}

func (h *Handler) handleJob(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/document-parse/jobs/")
	path := "/v1/document-parse/jobs/" + url.PathEscape(id)
	status, body, ct := h.callCloud(r, r.Method, path, nil, "")
	if status < 400 {
		body = normalizeJob(body)
	}
	h.writeRaw(w, status, body, ct)
}

func (h *Handler) handleKIE(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeJSON(w, 400, map[string]string{"error": "读取请求体失败"})
		return
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil || payload == nil {
		h.writeJSON(w, 400, map[string]string{"error": "请求体不是合法 JSON 对象"})
		return
	}
	_, _, model := h.settings(r)
	if _, exists := payload["model"]; !exists {
		payload["model"] = model
	}
	encoded, _ := json.Marshal(payload)
	status, body, ct := h.callCloud(r, http.MethodPost, "/v1/kie", bytes.NewReader(encoded), "application/json")
	h.writeRaw(w, status, body, ct)
}

func (h *Handler) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	file, err := h.static.Open(name)
	if err != nil {
		file, err = h.static.Open("index.html") // SPA fallback
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	contentType := mime.TypeByExtension(filepath.Ext(name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}

// ServeHTTP routes frontend requests and API requests through one handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	recorder := &statusWriter{ResponseWriter: w}
	w = recorder
	defer func() {
		path := r.URL.Path
		if strings.HasPrefix(path, "/api/") || path == "/health" || strings.HasPrefix(path, "/v1/") {
			h.log.Debug("http", "%s %s -> %d (%v)", r.Method, path, recorder.code, time.Since(started))
		}
	}()

	// WebView2 hands Wails a header map whose keys may be lower-case. Go's
	// Header.Get only finds canonical keys, so normalise them before parsing
	// multipart bodies or reading custom X-ModelBest-* headers.
	canonical := make(http.Header, len(r.Header))
	for key, values := range r.Header {
		canonical[http.CanonicalHeaderKey(key)] = values
	}
	r.Header = canonical

	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-ModelBest-Api-Key, X-ModelBest-Base-Url, X-ModelBest-Model")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	path := r.URL.Path
	apiKey, baseURL, model := h.settings(r)

	switch {
	case r.Method == http.MethodPost && path == "/api/log":
		h.handleClientLog(w, r)
	case path == "/health":
		h.writeJSON(w, 200, map[string]interface{}{
			"status": "ok", "configured": apiKey != "", "base_url": baseURL, "model": model,
		})
	case r.Method == http.MethodGet && path == "/api/app/info":
		h.writeJSON(w, 200, map[string]interface{}{
			"dataDir": h.dataDir, "configured": apiKey != "",
			"baseUrl": baseURL, "model": model,
		})
	case r.Method == http.MethodPost && path == "/api/document-parse/jobs":
		h.handleCreateJob(w, r)
	case strings.HasPrefix(path, "/api/document-parse/jobs/") && (r.Method == http.MethodGet || r.Method == http.MethodDelete):
		h.handleJob(w, r)
	case r.Method == http.MethodPost && path == "/api/kie":
		h.handleKIE(w, r)
	case r.Method == http.MethodGet && path == "/api/image-parse/history":
		h.handleHistoryList(w, r)
	case r.Method == http.MethodPost && path == "/api/image-parse/history/mark-failed":
		h.handleMarkFailed(w, r)
	case r.Method == http.MethodGet && path == "/api/image-parse/history/find":
		h.handleHistoryFind(w, r)
	case r.Method == http.MethodPost && path == "/api/image-parse/history":
		h.handleHistorySave(w, r, "")
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/rename") &&
		strings.HasPrefix(path, "/api/image-parse/history/"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/image-parse/history/"), "/rename")
		h.handleHistoryRename(w, r, id)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/export") &&
		strings.HasPrefix(path, "/api/image-parse/history/"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/image-parse/history/"), "/export")
		h.handleProjectExport(w, id)
	case strings.HasPrefix(path, "/api/image-parse/history/"):
		id := strings.TrimPrefix(path, "/api/image-parse/history/")
		switch r.Method {
		case http.MethodGet:
			h.handleHistoryGet(w, id)
		case http.MethodPut:
			h.handleHistorySave(w, r, id)
		case http.MethodDelete:
			h.handleHistoryDelete(w, id)
		default:
			h.writeJSON(w, 405, map[string]string{"error": "不支持的方法"})
		}
	case (r.Method == http.MethodGet || r.Method == http.MethodPost) && path == "/api/history/export":
		h.handleHistoryExport(w)
	case r.Method == http.MethodPost && path == "/api/history/import":
		h.handleHistoryImport(w, r)
	case strings.HasPrefix(path, "/v1/"):
		var body io.Reader
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			body = r.Body
		}
		status, raw, ct := h.callCloud(r, r.Method, path, body, r.Header.Get("Content-Type"))
		h.writeRaw(w, status, raw, ct)
	case r.Method == http.MethodGet:
		h.handleStatic(w, r)
	default:
		h.writeJSON(w, 404, map[string]string{"error": "未知接口: " + path})
	}
}
