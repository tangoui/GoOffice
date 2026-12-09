package history

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotOnSave(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "report.docx")
	data := bytes.Repeat([]byte("This is the saved document."), 2048)
	writeFile(t, doc, data)
	versions := New(dir)
	now := time.Date(2026, 12, 9, 11, 0, 0, 0, time.Local)
	if err := versions.Record(doc, doc, Saved, now, DefaultLimit); err != nil {
		t.Fatal(err)
	}
	list, err := New(dir).List(doc)
	if err != nil || len(list) != 1 {
		t.Fatalf("versions = %v, %v", list, err)
	}
	if list[0].Source != Saved || !list[0].Time.Equal(now) || list[0].Size >= int64(len(data)) {
		t.Fatalf("snapshot = %+v", list[0])
	}
	out := filepath.Join(dir, "copy.docx")
	if err := versions.Extract(context.Background(), doc, list[0].ID, out); err != nil {
		t.Fatal(err)
	}
	assertContent(t, out, data)
}

func TestRetentionPolicy(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "report.docx")
	writeFile(t, doc, []byte("content"))
	versions := New(dir)
	now := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	ages := []time.Duration{57*24*time.Hour + time.Minute, 57 * 24 * time.Hour, 5*24*time.Hour + time.Minute, 5 * 24 * time.Hour, 3 * time.Hour, time.Hour, 0}
	for _, age := range ages {
		if err := versions.Record(doc, doc, Saved, now.Add(-age), DefaultLimit); err != nil {
			t.Fatal(err)
		}
	}
	list, err := versions.List(doc)
	if err != nil || len(list) != 5 {
		t.Fatalf("versions = %v, %v", list, err)
	}
	for i, age := range []time.Duration{0, time.Hour, 3 * time.Hour, 5 * 24 * time.Hour, 57 * 24 * time.Hour} {
		if !list[i].Time.Equal(now.Add(-age)) {
			t.Errorf("version %d = %v", i, list[i].Time)
		}
	}
	if err := versions.Record(doc, doc, Saved, now.Add(time.Second), list[0].Size); err != nil {
		t.Fatal(err)
	}
	list, err = versions.List(doc)
	if err != nil || len(list) != 1 {
		t.Fatalf("versions under cap = %v, %v", list, err)
	}
}

func TestRestoreBacksUpCurrent(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "report.docx")
	current := filepath.Join(dir, "unsaved.docx")
	old, edited := []byte("first version"), []byte("unsaved edit")
	writeFile(t, doc, old)
	writeFile(t, current, edited)
	now := time.Now()
	versions := New(dir)
	if err := versions.Record(doc, doc, Saved, now.Add(-time.Hour), DefaultLimit); err != nil {
		t.Fatal(err)
	}
	list, err := versions.List(doc)
	if err != nil || len(list) != 1 {
		t.Fatalf("versions = %v, %v", list, err)
	}
	base, err := os.Stat(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, doc, []byte("external edit"))
	err = versions.Restore(context.Background(), doc, list[0].ID, current, base, now, DefaultLimit)
	if !errors.Is(err, ErrExternalChange) {
		t.Fatalf("restore after external edit = %v", err)
	}
	assertContent(t, doc, []byte("external edit"))
	if err := versions.Restore(context.Background(), doc, list[0].ID, current, nil, now, DefaultLimit); err != nil {
		t.Fatal(err)
	}
	assertContent(t, doc, old)
	list, err = versions.List(doc)
	if err != nil || len(list) != 2 || list[0].Source != Backup {
		t.Fatalf("versions after restore = %v, %v", list, err)
	}
	backup := filepath.Join(dir, "backup.docx")
	if err := versions.Extract(context.Background(), doc, list[0].ID, backup); err != nil {
		t.Fatal(err)
	}
	assertContent(t, backup, edited)
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func assertContent(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s: read %d bytes, want %d, error %v", path, len(got), len(want), err)
	}
}
