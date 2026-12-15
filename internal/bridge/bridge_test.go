package bridge

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func newTestHandler(t *testing.T, baseURL string) *Handler {
	t.Helper()
	dir := t.TempDir()
	config := map[string]string{
		"apiKey": "test-key", "baseUrl": baseURL, "model": "MiniCPM-OCR-1.0",
	}
	raw, _ := json.Marshal(config)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	static := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>ok</html>")},
	}
	handler, err := NewHandler(dir, static)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handler.store.Close() })
	return handler
}

func TestCreateJobAndKIE(t *testing.T) {
	var gotAuth, gotModel, gotSeal, gotFile string
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/v1/document-parse/jobs":
			_ = r.ParseMultipartForm(1 << 20)
			gotModel = r.FormValue("model")
			gotSeal = r.FormValue("recognize_seal")
			file, _, err := r.FormFile("file")
			if err == nil {
				data, _ := io.ReadAll(file)
				gotFile = string(data)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"job-1","status":"running","pages_done":0,"pages_total":1,"pages":[]}`)
		case "/v1/kie":
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotModel, _ = body["model"].(string)
			_, _ = io.WriteString(w, `{"choices":[],"minicpm_ocr":{}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer cloud.Close()

	h := newTestHandler(t, cloud.URL)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, _ := writer.CreateFormFile("file", "a.png")
	_, _ = part.Write([]byte("image-bytes"))
	_ = writer.WriteField("upright", "true")
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/document-parse/jobs", &form)
	// Simulate WebView2's lower-case header keys.
	req.Header = http.Header{"content-type": []string{writer.FormDataContentType()}}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("create job status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotAuth != "Bearer test-key" || gotModel != "MiniCPM-OCR-1.0" || gotSeal != "true" || gotFile != "image-bytes" {
		t.Fatalf("bad forwarding: auth=%q model=%q seal=%q file=%q", gotAuth, gotModel, gotSeal, gotFile)
	}
	var job map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}
	if job["status"] != "Running" {
		t.Fatalf("status not normalised: %v", job["status"])
	}

	kieBody := bytes.NewBufferString(`{"image":"abc","fields":["金额"]}`)
	req = httptest.NewRequest(http.MethodPost, "/api/kie", kieBody)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("kie status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotModel != "MiniCPM-OCR-1.0" {
		t.Fatalf("kie model not injected: %q", gotModel)
	}
}

func TestCreateJobAcceptsBase64JSON(t *testing.T) {
	var gotFile string
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		file, _, err := r.FormFile("file")
		if err == nil {
			data, _ := io.ReadAll(file)
			gotFile = string(data)
		}
		_, _ = io.WriteString(w, `{"id":"job-2","status":"Running","pages_done":0,"pages_total":1,"pages":[]}`)
	}))
	defer cloud.Close()
	h := newTestHandler(t, cloud.URL)

	payload := map[string]string{
		"image":   base64.StdEncoding.EncodeToString([]byte("json-image-bytes")),
		"name":    "shot.png",
		"upright": "true",
	}
	encoded, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/document-parse/jobs", bytes.NewReader(encoded))
	req.Header = http.Header{"content-type": []string{"application/json"}}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotFile != "json-image-bytes" {
		t.Fatalf("bad forwarded file: %q", gotFile)
	}
}

func TestHistoryExportEndpointIsGET(t *testing.T) {
	h := newTestHandler(t, "https://example.invalid")
	_, err := h.store.Save("", map[string]interface{}{
		"mode":       "standard",
		"attachment": map[string]interface{}{"id": "doc-1", "name": "a.pdf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/history/export", nil))
	if rec.Code != 200 {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("bad content type: %q", rec.Header().Get("Content-Type"))
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("PK")) {
		t.Fatalf("export is not a zip: %q", rec.Body.Bytes()[:16])
	}
}

func TestProjectZipCanBeImported(t *testing.T) {
	h := newTestHandler(t, "https://example.invalid")
	summary, err := h.store.Save("", map[string]interface{}{
		"mode":       "standard",
		"attachment": map[string]interface{}{"id": "doc-project", "name": "p.png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var zipData bytes.Buffer
	if err := h.store.ExportProject(summary.ID, &zipData); err != nil {
		t.Fatal(err)
	}
	if err := h.store.Delete(summary.ID); err != nil {
		t.Fatal(err)
	}
	count, err := h.store.Import(zipData.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 imported project, got %d", count)
	}
	entry, err := h.store.Get(summary.ID)
	if err != nil {
		t.Fatalf("imported project not found: %v", err)
	}
	if entry.Snapshot["mode"] != "standard" {
		t.Fatalf("bad imported snapshot: %v", entry.Snapshot)
	}
}

func TestHistoryImportEndpoint(t *testing.T) {
	h := newTestHandler(t, "https://example.invalid")
	snapshot := map[string]interface{}{
		"mode":       "standard",
		"attachment": map[string]interface{}{"id": "doc-1", "name": "a.pdf"},
	}
	if _, err := h.store.Save("", snapshot); err != nil {
		t.Fatal(err)
	}
	var zipData bytes.Buffer
	if err := h.store.Export(&zipData); err != nil {
		t.Fatal(err)
	}

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, _ := writer.CreateFormFile("file", "history.zip")
	_, _ = part.Write(zipData.Bytes())
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/history/import", &form)
	req.Header = http.Header{"content-type": []string{writer.FormDataContentType()}}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["imported"] != float64(1) {
		t.Fatalf("bad import result: %v", result)
	}
}
