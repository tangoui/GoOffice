package pdfview

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
)

var testEngine = sync.OnceValues(func() (engine.Engine, error) { return engine.New(engine.Options{Instances: 1}) })

func openSession(t *testing.T) (*Session, string) {
	t.Helper()
	e, err := testEngine()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../core/pdf/testdata/simple.pdf")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "source.pdf")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), e, path, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func note() engine.Annot {
	return engine.Annot{
		Type: "note", Author: "我", Contents: "预算批注", Opacity: 1, Width: 1,
		Color: color.NRGBA{R: 230, A: 255}, Rect: engine.Rect{Min: Point{X: 20, Y: 20}, Max: Point{X: 40, Y: 40}},
	}
}

func notes(t *testing.T, doc engine.Doc) []engine.Annot {
	t.Helper()
	items, err := doc.Annotations(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestAnnotUndoRedo(t *testing.T) {
	s, _ := openSession(t)
	ctx := t.Context()
	initialRevision := s.Rev()
	a := note()
	id, err := s.AddAnnot(ctx, 0, a)
	if err != nil || !s.Dirty() || s.Rev() <= initialRevision {
		t.Fatalf("add = %s %v, dirty = %t, revision = %d", id, err, s.Dirty(), s.Rev())
	}
	a.ID, a.Contents = id, "新批注"
	if err := s.UpdateAnnot(ctx, 0, a); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAnnot(ctx, 0, id); err != nil {
		t.Fatal(err)
	}
	if !s.Undo() || notes(t, s.Doc())[0].Contents != "新批注" {
		t.Fatal("undo deletion did not restore updated note")
	}
	if !s.Undo() || notes(t, s.Doc())[0].Contents != "预算批注" {
		t.Fatal("undo update did not restore original note")
	}
	if !s.Undo() || len(notes(t, s.Doc())) != 0 || s.Dirty() || s.Undo() {
		t.Fatal("undo insertion did not restore the clean document")
	}
	if !s.Redo() || notes(t, s.Doc())[0].ID != id || !s.Redo() || !s.Redo() || len(notes(t, s.Doc())) != 0 || !s.Dirty() {
		t.Fatal("redo did not replay the three edits")
	}
}

func TestPageOpsUndo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		run      func(*Session) error
		want     []int
		rotation int
	}{
		{"rotate", func(s *Session) error { return s.Rotate([]int{1}, 90) }, []int{1, 2, 3}, 90},
		{"delete", func(s *Session) error { return s.DeletePages([]int{2}) }, []int{1, 3}, 0},
		{"insert", func(s *Session) error { return s.InsertBlank(1) }, []int{1, 0, 2, 3}, 0},
		{"move", func(s *Session) error { return s.Move([]int{3, 1}, 2) }, []int{3, 1, 2}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := openSession(t)
			if err := tc.run(s); err != nil {
				t.Fatal(err)
			}
			checkPages(t, s.Doc(), tc.want, tc.rotation)
			if !s.Undo() {
				t.Fatal("undo failed")
			}
			checkPages(t, s.Doc(), []int{1, 2, 3}, 0)
			if !s.Redo() {
				t.Fatal("redo failed")
			}
			checkPages(t, s.Doc(), tc.want, tc.rotation)
		})
	}
}

func checkPages(t *testing.T, doc engine.Doc, want []int, rotation int) {
	t.Helper()
	var got []int
	for i := range doc.PageCount() {
		page, err := doc.Text(t.Context(), i)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for j := 1; j <= 3; j++ {
			if strings.Contains(string(page.Runes), "page "+strconv.Itoa(j)) {
				n = j
			}
		}
		got = append(got, n)
	}
	if !slices.Equal(got, want) || doc.PageRotation(0) != rotation {
		t.Fatalf("pages = %v rotation = %d, want %v rotation = %d", got, doc.PageRotation(0), want, rotation)
	}
}

func TestDeleteAllRefused(t *testing.T) {
	previous := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(previous) })
	i18n.SetLocale("zh-CN")
	s, _ := openSession(t)
	if err := s.DeletePages([]int{1, 2, 3}); err == nil || err.Error() != "不能删除全部页面" {
		t.Fatalf("delete all = %v", err)
	}
	if s.Doc().PageCount() != 3 || s.Dirty() {
		t.Fatal("document changed after rejected deletion")
	}
}

func TestSaveRoundTrip(t *testing.T) {
	s, path := openSession(t)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddAnnot(t.Context(), 0, note()); err != nil {
		t.Fatal(err)
	}
	beforeSave, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(beforeSave, original) {
		t.Fatal("source changed before Save", err)
	}
	if err := s.Save(t.Context()); err != nil || s.Dirty() {
		t.Fatalf("save = %v dirty = %t", err, s.Dirty())
	}
	e, _ := testEngine()
	doc, err := e.Open(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if got := notes(t, doc); len(got) != 1 || got[0].Contents != note().Contents {
		t.Fatalf("reopened annotations = %+v", got)
	}
	if !s.Undo() || !s.Dirty() || !s.Redo() || s.Dirty() {
		t.Fatal("dirty flag did not follow undo/redo across save")
	}
}

func TestCloseRemovesTemp(t *testing.T) {
	s, _ := openSession(t)
	if err := s.Rotate([]int{1}, 90); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Fatalf("working directory still exists: %v", err)
	}
}

func TestRedactSessionCanUndoUntilSaved(t *testing.T) {
	s, path := openSession(t)
	ctx := t.Context()
	if _, err := s.AddAnnot(ctx, 0, note()); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRedactions(ctx, map[int][]engine.Rect{0: {note().Rect}}); err != nil {
		t.Fatal(err)
	}
	if !s.Dirty() || len(notes(t, s.Doc())) != 0 {
		t.Fatal("redaction should remove the annotation in the working copy")
	}
	if !s.Undo() || len(notes(t, s.Doc())) != 1 {
		t.Fatal("undo should recover the original annotation before saving")
	}
	if !s.Redo() || len(notes(t, s.Doc())) != 0 {
		t.Fatal("redo should reapply the redaction")
	}
	if err := s.Save(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Undo() || s.Dirty() {
		t.Fatal("saving must drop access to the pre-redaction revision in undo")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte("startxref")) != 1 {
		t.Fatal("saving redaction preserved source history")
	}
}

func TestEncryptedPageOrganizationUsesOpenPassword(t *testing.T) {
	eng, err := testEngine()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), eng, "../../core/pdf/testdata/encrypted.pdf", "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Rotate([]int{1}, 90); err != nil {
		t.Fatal(err)
	}
	if got := s.Doc().PageRotation(0); got != 90 {
		t.Fatalf("rotation = %d", got)
	}
}
