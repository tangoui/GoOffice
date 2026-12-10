package legacyppt

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/ooxml/pptx"
)

func pptFixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readFixture(t *testing.T, data []byte) *pptx.Presentation {
	t.Helper()
	out, err := Read(context.Background(), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return out.Presentation
}

func TestPptSlidesTextShapes(t *testing.T) {
	p := readFixture(t, pptFixture(t, "basic_test_ppt_file.ppt"))
	if len(p.Slides) != 2 {
		t.Fatalf("imported %d slides, want 2", len(p.Slides))
	}
	first := p.Slides[0]
	if first.Layout == nil || first.Layout.Master == nil {
		t.Fatal("missing slide master")
	}
	var text strings.Builder
	for _, shape := range first.Shapes {
		if sp, ok := shape.(*pptx.SpShape); ok && sp.Text != nil && sp.Geom != "" && sp.Xfrm.ExtCX > 0 {
			for _, p := range sp.Text.Paras {
				for _, run := range p.Runs {
					text.WriteString(run.Text)
				}
			}
		}
	}
	if strings.TrimSpace(text.String()) == "" {
		t.Fatal("missing editable text")
	}
	path := filepath.Join(t.TempDir(), "legacy.pptx")
	if err := p.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(context.Background(), path)
	if err != nil || len(reopened.Slides) != 2 || len(reopened.Masters) != len(p.Masters) {
		t.Fatalf("saved presentation failed round-trip: %v", err)
	}
}

func TestPptImagesNotes(t *testing.T) {
	p := readFixture(t, pptFixture(t, "pictures.ppt"))
	found := false
	for _, slide := range p.Slides {
		for _, shape := range slide.Shapes {
			if pic, ok := shape.(*pptx.Pic); ok {
				data, err := p.ImageData(slide, pic.RelID)
				found = found || err == nil && len(data) > 0
			}
		}
	}
	if !found {
		t.Fatal("missing embedded slide picture")
	}
	notes := readFixture(t, makeNotesPPT(t))
	if got := notes.Slides[0].Notes; got != "Speaker notes" {
		t.Fatalf("notes = %q", got)
	}
}

func FuzzPptRead(f *testing.F) {
	f.Add([]byte{})
	f.Add(pptFixture(f, "basic_test_ppt_file.ppt"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Read(context.Background(), bytes.NewReader(data), int64(len(data)))
	})
}

// Build a document with one slide and a separately persisted notes container.
func makeNotesPPT(t *testing.T) []byte {
	t.Helper()
	order := binary.LittleEndian
	record := func(id, options uint16, parts ...[]byte) []byte {
		b := make([]byte, 8)
		order.PutUint16(b, options)
		order.PutUint16(b[2:], id)
		for _, p := range parts {
			b = append(b, p...)
		}
		order.PutUint32(b[4:], uint32(len(b)-8))
		return b
	}
	persist := func(id, ref uint32) []byte {
		b := make([]byte, 20)
		order.PutUint32(b, id)
		order.PutUint32(b[12:], ref)
		return record(0x03f3, 0, b)
	}
	doc := record(0x03e8, 15,
		record(0x0ff0, 15, persist(2, 256)),
		record(0x0ff0, 0x2f, persist(3, 300)),
	)
	slideAtom := make([]byte, 24)
	order.PutUint32(slideAtom[16:], 300)
	slide := record(0x03ee, 15, record(0x03ef, 2, slideAtom))
	notes := record(0x03f0, 15, record(0x040c, 15, record(0xf004, 15, record(0xf00d, 0,
		record(0x0f9f, 0, []byte{2, 0, 0, 0}), record(0x0fa8, 0, []byte("Speaker notes"))))))
	stream := append(bytes.Clone(doc), slide...)
	stream = append(stream, notes...)
	directory := make([]byte, 16)
	order.PutUint32(directory, 3<<20|1)
	order.PutUint32(directory[8:], uint32(len(doc)))
	order.PutUint32(directory[12:], uint32(len(doc)+len(slide)))
	edit := make([]byte, 28)
	order.PutUint32(edit[12:], uint32(len(stream)))
	order.PutUint32(edit[16:], 1)
	stream = append(stream, record(0x1772, 0, directory)...)
	user := make([]byte, 24)
	order.PutUint32(user[4:], 0xe391c05f)
	order.PutUint32(user[8:], uint32(len(stream)))
	stream = append(stream, record(0x0ff5, 0, edit)...)
	var out bytes.Buffer
	if err := cfb.Write(&out, 512, map[string][]byte{"PowerPoint Document": stream, "Current User": record(0x0ff6, 0, user)}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
