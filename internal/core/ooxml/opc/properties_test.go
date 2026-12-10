package opc_test

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
)

type propertyDocument interface {
	Properties() (opc.Properties, error)
	SetProperties(opc.Properties) error
}

func TestPropsSave(t *testing.T) {
	want := opc.Properties{Title: "季度汇报 <草稿>", Author: "陈静", Company: "文档组", Keywords: "报告; 2026"}
	for _, ext := range []string{".docx", ".xlsx", ".pptx"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test"+ext)
			var source propertyDocument
			var save func() error
			var reopen func() (propertyDocument, error)
			switch ext {
			case ".docx":
				d := docx.New()
				source, save = d, func() error { return d.Save(t.Context(), path) }
				reopen = func() (propertyDocument, error) { return docx.Open(t.Context(), path) }
			case ".pptx":
				d := pptx.New()
				source, save = d, func() error { return d.Save(t.Context(), path) }
				reopen = func() (propertyDocument, error) { return pptx.Open(t.Context(), path) }
			case ".xlsx":
				d := sheet.NewWorkbook()
				defer d.Close()
				source, save = d, func() error { return d.Save(t.Context(), path) }
				reopen = func() (propertyDocument, error) { return sheet.Open(t.Context(), path) }
			}
			if err := source.SetProperties(want); err != nil {
				t.Fatal(err)
			}
			if err := save(); err != nil {
				t.Fatal(err)
			}
			d, err := reopen()
			if err != nil {
				t.Fatal(err)
			}
			if c, ok := d.(interface{ Close() error }); ok {
				defer c.Close()
			}
			got, err := d.Properties()
			if err != nil || got != want {
				t.Fatalf("properties = %+v, %v", got, err)
			}
		})
	}
}
