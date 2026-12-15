package bridge

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver: cross-compiles without cgo
)

// HistorySummary is the lightweight row used by the sidebar list.
type HistorySummary struct {
	ID           string `json:"id"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
	AttachmentID string `json:"attachmentId"`
	Name         string `json:"name"`
	DisplayName  string `json:"displayName"`
	Mode         string `json:"mode,omitempty"`
	Status       string `json:"status,omitempty"`
	FileSize     int64  `json:"fileSize,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
}

// HistoryEntry is a full record returned when a row is opened.
type HistoryEntry struct {
	ID        string                 `json:"id"`
	CreatedAt int64                  `json:"createdAt"`
	Snapshot  map[string]interface{} `json:"snapshot"`
}

type exportEntry struct {
	ID        string                 `json:"id"`
	CreatedAt int64                  `json:"createdAt"`
	Task      string                 `json:"task"`
	Snapshot  map[string]interface{} `json:"snapshot"`
}

// HistoryStore persists OCR snapshots in SQLite.
type HistoryStore struct {
	db *sql.DB
}

// ensureColumns upgrades an older database in place.
func ensureColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(history)`)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var index int
		var name, columnType string
		var notNull int
		var defaultValue sql.NullString
		var primaryKey int
		if err := rows.Scan(&index, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	rows.Close()
	for name, definition := range map[string]string{
		"updated_at":   "INTEGER NOT NULL DEFAULT 0",
		"display_name": "TEXT NOT NULL DEFAULT ''",
		"status":       "TEXT NOT NULL DEFAULT ''",
		"settings":     "TEXT NOT NULL DEFAULT ''",
		"sha256":       "TEXT NOT NULL DEFAULT ''",
		"file_size":    "INTEGER NOT NULL DEFAULT 0",
	} {
		if !existing[name] {
			if _, err := db.Exec(`ALTER TABLE history ADD COLUMN ` + name + ` ` + definition); err != nil {
				return err
			}
		}
	}
	return nil
}

// OpenHistory opens (and initialises) the SQLite database.
func OpenHistory(path string) (*HistoryStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
		db.Close()
		return nil, err
	}
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS history (
			id           TEXT PRIMARY KEY,
			created_at   INTEGER NOT NULL,
			task         TEXT NOT NULL,
			attachment_id TEXT NOT NULL,
			name         TEXT NOT NULL,
			mode         TEXT NOT NULL,
			snapshot     TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_history_task ON history(task, created_at DESC);
	`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumns(db); err != nil {
		db.Close()
		return nil, err
	}
	return &HistoryStore{db: db}, nil
}

func (s *HistoryStore) Close() error { return s.db.Close() }

func snapshotAttachment(snapshot map[string]interface{}) (string, string) {
	attachment, _ := snapshot["attachment"].(map[string]interface{})
	id, _ := attachment["id"].(string)
	name, _ := attachment["name"].(string)
	if name == "" {
		name = "未命名文档"
	}
	return id, name
}

func taskOf(snapshot map[string]interface{}) string {
	mode, _ := snapshot["mode"].(string)
	if mode == "kie" {
		return "kie"
	}
	return "standard"
}

func originalInfo(snapshot map[string]interface{}) (int64, string) {
	attachment, _ := snapshot["attachment"].(map[string]interface{})
	var size int64
	if value, ok := attachment["size"].(float64); ok {
		size = int64(value)
	}
	dataURL, _ := attachment["dataUrl"].(string)
	if !strings.HasPrefix(dataURL, "data:") {
		return size, ""
	}
	comma := strings.Index(dataURL, ",")
	if comma < 0 {
		return size, ""
	}
	decoded, err := base64.StdEncoding.DecodeString(dataURL[comma+1:])
	if err != nil || len(decoded) == 0 {
		return size, ""
	}
	sum := sha256.Sum256(decoded)
	return int64(len(decoded)), hex.EncodeToString(sum[:])
}

func statusOf(snapshot map[string]interface{}) string {
	markdown, _ := snapshot["markdown"].(string)
	layout, _ := snapshot["layout"].([]interface{})
	if markdown != "" || len(layout) > 0 || snapshot["pdf"] != nil {
		return "Success"
	}
	return "Running"
}

func settingsOf(snapshot map[string]interface{}) string {
	settings := map[string]interface{}{
		"mode":        snapshot["mode"],
		"hasRotation": snapshot["rotation"] != nil,
	}
	if fields, ok := snapshot["fields"]; ok {
		settings["fields"] = fields
	}
	raw, _ := json.Marshal(settings)
	return string(raw)
}

// Save inserts or updates a project. When id is empty, an existing record for
// the same document and task is reused so multi-page autosaves do not pile up.
func (s *HistoryStore) Save(id string, snapshot map[string]interface{}) (HistorySummary, error) {
	attachmentID, name := snapshotAttachment(snapshot)
	task := taskOf(snapshot)
	mode, _ := snapshot["mode"].(string)
	now := time.Now().UnixMilli()
	createdAt := now

	if id != "" {
		_ = s.db.QueryRow(`SELECT created_at FROM history WHERE id=?`, id).Scan(&createdAt)
	} else {
		var existing string
		if err := s.db.QueryRow(
			`SELECT id, created_at FROM history WHERE attachment_id=? AND task=? ORDER BY updated_at DESC LIMIT 1`,
			attachmentID, task,
		).Scan(&existing, &createdAt); err == nil {
			id = existing
		}
	}
	if id == "" {
		id = "hist-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}

	fileSize, digest := originalInfo(snapshot)
	status := statusOf(snapshot)
	settings := settingsOf(snapshot)
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return HistorySummary{}, err
	}
	_, err = s.db.Exec(`
		INSERT INTO history (id, created_at, updated_at, task, attachment_id, name, display_name, mode, status, settings, sha256, file_size, snapshot)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			updated_at=excluded.updated_at, task=excluded.task,
			attachment_id=excluded.attachment_id, name=excluded.name,
			display_name=excluded.display_name, mode=excluded.mode,
			status=excluded.status, settings=excluded.settings,
			sha256=excluded.sha256, file_size=excluded.file_size,
			snapshot=excluded.snapshot`,
		id, createdAt, now, task, attachmentID, name, name, mode, status, settings, digest, fileSize, string(raw),
	)
	if err != nil {
		return HistorySummary{}, err
	}
	return HistorySummary{
		ID: id, CreatedAt: createdAt, UpdatedAt: now, AttachmentID: attachmentID,
		Name: name, DisplayName: name, Mode: mode, Status: status,
		FileSize: fileSize, SHA256: digest,
	}, nil
}

// List returns summaries for one task, newest first.
func (s *HistoryStore) List(task string, offset int) ([]HistorySummary, bool, error) {
	const limit = 50
	rows, err := s.db.Query(`
		SELECT id, created_at, updated_at, attachment_id, name, display_name, mode, status, sha256, file_size
		FROM history WHERE (? = '' OR task = ?)
		ORDER BY updated_at DESC, created_at DESC LIMIT ? OFFSET ?`, task, task, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	list := []HistorySummary{}
	for rows.Next() {
		var item HistorySummary
		if err := rows.Scan(
			&item.ID, &item.CreatedAt, &item.UpdatedAt, &item.AttachmentID, &item.Name,
			&item.DisplayName, &item.Mode, &item.Status, &item.SHA256, &item.FileSize,
		); err != nil {
			return nil, false, err
		}
		list = append(list, item)
	}
	hasMore := len(list) > limit
	if hasMore {
		list = list[:limit]
	}
	return list, hasMore, nil
}

// Get returns a full history entry.
func (s *HistoryStore) Get(id string) (HistoryEntry, error) {
	var entry HistoryEntry
	var raw string
	err := s.db.QueryRow(`SELECT id, created_at, snapshot FROM history WHERE id=?`, id).
		Scan(&entry.ID, &entry.CreatedAt, &raw)
	if err != nil {
		return entry, err
	}
	if err := json.Unmarshal([]byte(raw), &entry.Snapshot); err != nil {
		return entry, err
	}
	return entry, nil
}

// Delete removes one entry.
func (s *HistoryStore) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM history WHERE id=?`, id)
	return err
}

// Rename changes both the summary and the snapshot attachment name.
func (s *HistoryStore) Rename(id, name string) error {
	if strings.TrimSpace(name) == "" {
		return errNoHistoryFile
	}
	entry, err := s.Get(id)
	if err != nil {
		return err
	}
	if attachment, ok := entry.Snapshot["attachment"].(map[string]interface{}); ok {
		attachment["name"] = name
		entry.Snapshot["attachment"] = attachment
	}
	raw, _ := json.Marshal(entry.Snapshot)
	_, err = s.db.Exec(`UPDATE history SET name=?, display_name=?, updated_at=?, snapshot=? WHERE id=?`,
		name, name, time.Now().UnixMilli(), string(raw), id)
	return err
}

// MarkFailedByAttachment flags the latest project for a file as failed.
func (s *HistoryStore) MarkFailedByAttachment(attachmentID string) error {
	_, err := s.db.Exec(`UPDATE history SET status='Failed', updated_at=? WHERE attachment_id=?`,
		time.Now().UnixMilli(), attachmentID)
	return err
}

// FindByNameAndSize is used to detect re-uploads of the same original file.
func (s *HistoryStore) FindByNameAndSize(name string, size int64) (HistorySummary, bool, error) {
	var item HistorySummary
	err := s.db.QueryRow(`
		SELECT id, created_at, updated_at, attachment_id, name, display_name, mode, status, sha256, file_size
		FROM history WHERE name=? AND file_size=? ORDER BY updated_at DESC LIMIT 1`, name, size).
		Scan(&item.ID, &item.CreatedAt, &item.UpdatedAt, &item.AttachmentID, &item.Name,
			&item.DisplayName, &item.Mode, &item.Status, &item.SHA256, &item.FileSize)
	if err == sql.ErrNoRows {
		return item, false, nil
	}
	if err != nil {
		return item, false, err
	}
	return item, true, nil
}

// ExportProject writes one project (result + original file) into a zip.
func (s *HistoryStore) ExportProject(id string, w io.Writer) error {
	entry, err := s.Get(id)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	meta, err := zw.Create("project.json")
	if err != nil {
		return err
	}
	encoded, _ := json.MarshalIndent(entry, "", "  ")
	if _, err := meta.Write(encoded); err != nil {
		return err
	}
	attachment, _ := entry.Snapshot["attachment"].(map[string]interface{})
	name, _ := attachment["name"].(string)
	if name == "" {
		name = "original"
	}
	dataURL, _ := attachment["dataUrl"].(string)
	if strings.HasPrefix(dataURL, "data:") {
		if comma := strings.Index(dataURL, ","); comma >= 0 {
			if data, err := base64.StdEncoding.DecodeString(dataURL[comma+1:]); err == nil {
				file, err := zw.Create("original/" + name)
				if err != nil {
					return err
				}
				if _, err := file.Write(data); err != nil {
					return err
				}
			}
		}
	}
	return zw.Close()
}

// Export writes all history into a zip archive.
func (s *HistoryStore) Export(w io.Writer) error {
	rows, err := s.db.Query(`SELECT id, created_at, task, snapshot FROM history ORDER BY created_at DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	entries := []exportEntry{}
	for rows.Next() {
		var item exportEntry
		var raw string
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.Task, &raw); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(raw), &item.Snapshot); err != nil {
			return err
		}
		entries = append(entries, item)
	}
	zw := zip.NewWriter(w)
	file, err := zw.Create("history.json")
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if _, err := file.Write(encoded); err != nil {
		return err
	}
	readme, err := zw.Create("README.txt")
	if err != nil {
		return err
	}
	_, _ = io.WriteString(readme, "MiniCPM-OCR history export. Import this zip with the app's import button.\n")
	return zw.Close()
}

// Import inserts entries from an all-projects export (history.json) or from
// a single-project export (project.json).
func (s *HistoryStore) Import(data []byte) (int, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, err
	}
	var entries []exportEntry
	for _, file := range reader.File {
		if file.Name != "history.json" && file.Name != "project.json" {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			return 0, err
		}
		raw, err := io.ReadAll(opened)
		opened.Close()
		if err != nil {
			return 0, err
		}
		if file.Name == "project.json" {
			var entry HistoryEntry
			if err := json.Unmarshal(raw, &entry); err != nil {
				return 0, err
			}
			entries = append(entries, exportEntry{
				ID: entry.ID, CreatedAt: entry.CreatedAt,
				Task: taskOf(entry.Snapshot), Snapshot: entry.Snapshot,
			})
		} else if err := json.Unmarshal(raw, &entries); err != nil {
			return 0, err
		}
	}
	if len(entries) == 0 {
		return 0, errNoHistoryFile
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	for _, item := range entries {
		attachmentID, name := snapshotAttachment(item.Snapshot)
		mode, _ := item.Snapshot["mode"].(string)
		fileSize, digest := originalInfo(item.Snapshot)
		createdAt := item.CreatedAt
		if createdAt <= 0 {
			createdAt = now
		}
		updatedAt := now
		status := statusOf(item.Snapshot)
		settings := settingsOf(item.Snapshot)
		raw, err := json.Marshal(item.Snapshot)
		if err != nil {
			return 0, err
		}
		task := item.Task
		if task == "" {
			task = taskOf(item.Snapshot)
		}
		_, err = tx.Exec(`
			INSERT INTO history (id, created_at, updated_at, task, attachment_id, name, display_name, mode, status, settings, sha256, file_size, snapshot)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				created_at=excluded.created_at, updated_at=excluded.updated_at,
				task=excluded.task, attachment_id=excluded.attachment_id,
				name=excluded.name, display_name=excluded.display_name,
				mode=excluded.mode, status=excluded.status,
				settings=excluded.settings, sha256=excluded.sha256,
				file_size=excluded.file_size, snapshot=excluded.snapshot`,
			item.ID, createdAt, updatedAt, task, attachmentID, name, name,
			mode, status, settings, digest, fileSize, string(raw),
		)
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(entries), nil
}

var errNoHistoryFile = &historyError{"zip 中没有 history.json 或 project.json"}

type historyError struct{ message string }

func (e *historyError) Error() string { return e.message }

// ---- HTTP handlers ----

func (h *Handler) handleHistoryList(w http.ResponseWriter, r *http.Request) {
	task := r.URL.Query().Get("task")
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	list, hasMore, err := h.store.List(task, offset)
	if err != nil {
		h.log.Error("history", "list failed: %v", err)
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.log.Debug("history", "list task=%q offset=%d count=%d hasMore=%v", task, offset, len(list), hasMore)
	h.writeJSON(w, 200, map[string]interface{}{
		"list": list, "hasMore": hasMore, "migrationPending": false,
	})
}

func (h *Handler) handleHistorySave(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		Snapshot map[string]interface{} `json:"snapshot"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Snapshot == nil {
		h.writeJSON(w, 400, map[string]string{"error": "请求体缺少 snapshot"})
		return
	}
	summary, err := h.store.Save(id, body.Snapshot)
	if err != nil {
		h.log.Error("history", "save failed: %v", err)
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.log.Debug("history", "saved id=%s name=%q mode=%q attachmentId=%q", summary.ID, summary.Name, summary.Mode, summary.AttachmentID)
	h.writeJSON(w, 200, summary)
}

func (h *Handler) handleHistoryGet(w http.ResponseWriter, id string) {
	entry, err := h.store.Get(id)
	if err != nil {
		h.log.Warn("history", "get %s failed: %v", id, err)
		h.writeJSON(w, 404, map[string]string{"error": "没有这个历史记录"})
		return
	}
	keys := make([]string, 0, len(entry.Snapshot))
	for key := range entry.Snapshot {
		keys = append(keys, key)
	}
	h.log.Debug("history", "get %s -> keys=%v", id, keys)
	h.writeJSON(w, 200, entry)
}

func (h *Handler) handleHistoryDelete(w http.ResponseWriter, id string) {
	if err := h.store.Delete(id); err != nil {
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, 200, map[string]string{"status": "deleted"})
}

func (h *Handler) handleHistoryRename(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeJSON(w, 400, map[string]string{"error": "请求体缺少 name"})
		return
	}
	if err := h.store.Rename(id, body.Name); err != nil {
		h.log.Error("history", "rename %s failed: %v", id, err)
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.log.Info("history", "renamed %s to %q", id, body.Name)
	h.writeJSON(w, 200, map[string]string{"status": "renamed", "name": body.Name})
}

func (h *Handler) handleMarkFailed(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FileID string `json:"fileId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.FileID == "" {
		h.writeJSON(w, 400, map[string]string{"error": "缺少 fileId"})
		return
	}
	if err := h.store.MarkFailedByAttachment(body.FileID); err != nil {
		h.log.Error("history", "mark failed for %s: %v", body.FileID, err)
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.log.Info("history", "marked project for %s as Failed", body.FileID)
	h.writeJSON(w, 200, map[string]bool{"ok": true})
}

func (h *Handler) handleHistoryFind(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	size, _ := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	item, found, err := h.store.FindByNameAndSize(name, size)
	if err != nil {
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.writeJSON(w, 200, map[string]interface{}{"found": found, "project": item})
}

func (h *Handler) handleProjectExport(w http.ResponseWriter, id string) {
	var buffer bytes.Buffer
	if err := h.store.ExportProject(id, &buffer); err != nil {
		h.log.Error("history", "export project %s failed: %v", id, err)
		h.writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	h.log.Info("history", "exported project %s (%d bytes)", id, buffer.Len())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="project-`+id+`.zip"`)
	w.WriteHeader(200)
	_, _ = w.Write(buffer.Bytes())
}

func (h *Handler) handleHistoryExport(w http.ResponseWriter) {
	var buffer bytes.Buffer
	if err := h.store.Export(&buffer); err != nil {
		h.log.Error("history", "export failed: %v", err)
		h.writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	h.log.Info("history", "exported %d bytes", buffer.Len())
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="ocrgui-history.zip"`)
	w.WriteHeader(200)
	_, _ = w.Write(buffer.Bytes())
}

func (h *Handler) handleHistoryImport(w http.ResponseWriter, r *http.Request) {
	var data []byte
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Data string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "请求体不是合法 JSON"})
			return
		}
		decoded, err := base64.StdEncoding.DecodeString(body.Data)
		if err != nil || len(decoded) == 0 {
			h.writeJSON(w, 400, map[string]string{"error": "data 字段不是有效 base64"})
			return
		}
		data = decoded
	} else {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "需要 multipart/form-data 或 application/json"})
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "缺少 file 字段"})
			return
		}
		defer file.Close()
		data, err = io.ReadAll(file)
		if err != nil {
			h.writeJSON(w, 400, map[string]string{"error": "读取压缩文件失败"})
			return
		}
	}
	h.log.Debug("history", "import payload %d bytes prefix=%q", len(data), string(data[:min(len(data), 4)]))
	count, err := h.store.Import(data)
	if err != nil {
		h.log.Error("history", "import failed: %v", err)
		h.writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	h.log.Info("history", "imported %d records from zip (%d bytes)", count, len(data))
	h.writeJSON(w, 200, map[string]interface{}{"imported": count})
}
