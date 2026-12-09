package shell

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectFidelityUsesExistingLayout(t *testing.T) {
	for _, file := range []string{"ooxml/testdata/basic.docx", "sheet/testdata/basic.xlsx", "ooxml/testdata/basic.pptx"} {
		t.Run(file, func(t *testing.T) {
			doc, err := InspectFidelity(context.Background(), filepath.Join("../../core", file))
			if err != nil {
				t.Fatal(err)
			}
			if doc.Pages < 1 || strings.TrimSpace(doc.Text) == "" {
				t.Fatalf("pages=%d text=%q", doc.Pages, doc.Text)
			}
			page, err := doc.Render(0)
			if err != nil {
				t.Fatal(err)
			}
			if page.Bounds().Empty() {
				t.Fatal("empty image")
			}
		})
	}
}
