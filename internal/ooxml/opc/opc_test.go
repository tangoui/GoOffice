package opc

import (
	"archive/zip"
	"bytes"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func zipMembers(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]byte)
	for _, file := range z.File {
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[file.Name], err = io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestRoundTripIdentity(t *testing.T) {
	for _, name := range []string{"basic.docx", "ext.docx", "big.docx", "basic.pptx", "ext.pptx"} {
		t.Run(name, func(t *testing.T) {
			in := fixture(t, name)
			p, err := Open(bytes.NewReader(in), int64(len(in)))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := p.Save(&out); err != nil {
				t.Fatal(err)
			}
			if !maps.EqualFunc(zipMembers(t, in), zipMembers(t, out.Bytes()), bytes.Equal) {
				t.Fatal("ZIP members changed")
			}
			reopened, err := Open(bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			for _, part := range p.Parts() {
				if q := reopened.Part(part.Name); q == nil || q.ContentType != part.ContentType {
					t.Fatalf("content type changed for %s", part.Name)
				}
			}
		})
	}
}

func TestCorruptPackages(t *testing.T) {
	for name, part := range map[string]string{
		"nocontent.docx": "[Content_Types].xml",
		"badrel.docx":    "word/_rels/document.xml.rels",
		"badxml.pptx":    "ppt/slides/slide1.xml",
	} {
		t.Run(name, func(t *testing.T) {
			in := fixture(t, name)
			if _, err := Open(bytes.NewReader(in), int64(len(in))); err == nil || !strings.Contains(err.Error(), part) {
				t.Fatalf("want error naming %s, got %v", part, err)
			}
		})
	}
}

func TestAddRemovePart(t *testing.T) {
	in := fixture(t, "basic.docx")
	p, err := Open(bytes.NewReader(in), int64(len(in)))
	if err != nil {
		t.Fatal(err)
	}
	const source = "word/document.xml"
	const image = "word/media/added.png"
	p.AddPart(image, "image/png", []byte{1, 2, 3})
	id := p.AddRel(source, "image", "media/added.png")
	if id == "" {
		t.Fatal("no relationship ID")
	}
	path := filepath.Join(t.TempDir(), "saved.docx")
	reopen := func() *Package {
		t.Helper()
		if err := SaveFile(path, p); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Open(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	p = reopen()
	if img := p.Part(image); img == nil || img.ContentType != "image/png" || !bytes.Equal(img.Data(), []byte{1, 2, 3}) {
		t.Fatalf("missing image: %#v", img)
	}
	if !slices.ContainsFunc(p.Rels(source), func(r Rel) bool { return r.ID == id && r.Target == "media/added.png" }) {
		t.Fatal("missing relationship")
	}
	p.RemovePart(image)
	p = reopen()
	if p.Part(image) != nil || slices.ContainsFunc(p.Rels(source), func(r Rel) bool { return r.ID == id }) {
		t.Fatal("removed image or relationship still exists")
	}
	if strings.Contains(string(p.entries[contentTypes].data), image) {
		t.Fatal("removed image remains declared")
	}
}

func TestXMLWithUTF8BOM(t *testing.T) {
	p := New()
	p.AddPart("data.xml", "application/xml", []byte("\xef\xbb\xbf<root/>"))
	var archive bytes.Buffer
	if err := p.Save(&archive); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(bytes.NewReader(archive.Bytes()), int64(archive.Len())); err != nil {
		t.Fatal(err)
	}
}
