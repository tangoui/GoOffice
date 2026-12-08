package ooxml_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestFixtures(t *testing.T) {
	for _, name := range []string{"basic.docx", "ext.docx", "big.docx", "basic.pptx", "ext.pptx", "nocontent.docx", "badrel.docx", "badxml.pptx"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() > 500_000 {
				t.Fatalf("fixture size %d exceeds 500 KB", info.Size())
			}
			p, err := zip.OpenReader(path)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			if len(p.File) == 0 {
				t.Fatal("empty ZIP")
			}
		})
	}
}
