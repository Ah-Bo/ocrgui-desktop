package bridge

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestHistoryStoreSaveListGetExportImport(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenHistory(filepath.Join(dir, "ocr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	snapshot := map[string]interface{}{
		"mode":     "standard",
		"markdown": "hello",
		"attachment": map[string]interface{}{
			"id": "doc-1", "name": "report.pdf", "size": 1234,
		},
	}

	first, err := store.Save("", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Save("", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("autosave created duplicate rows: %s != %s", first.ID, second.ID)
	}
	if first.Name != "report.pdf" || first.AttachmentID != "doc-1" {
		t.Fatalf("bad summary: %+v", first)
	}

	list, hasMore, err := store.List("standard", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || hasMore {
		t.Fatalf("expected 1 row, got %d hasMore=%v", len(list), hasMore)
	}

	entry, err := store.Get(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Snapshot["markdown"] != "hello" {
		t.Fatalf("bad snapshot: %+v", entry.Snapshot)
	}

	var exported bytes.Buffer
	if err := store.Export(&exported); err != nil {
		t.Fatal(err)
	}
	if exported.Len() == 0 {
		t.Fatal("empty export")
	}

	otherPath := filepath.Join(dir, "imported.db")
	other, err := OpenHistory(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	count, err := other.Import(exported.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 imported row, got %d", count)
	}
	imported, _, err := other.List("standard", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported) != 1 || imported[0].ID != first.ID {
		t.Fatalf("bad imported list: %+v", imported)
	}
}
