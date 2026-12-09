package docx

import (
	"path/filepath"
	"testing"
)

func TestTextWatermarkRoundTrip(t *testing.T) {
	d := New()
	global := Watermark{Text: "机密", Color: "E5484D", Diagonal: true}
	local := Watermark{Text: "只在本页", Color: "2B6CF0"}
	if err := d.SetWatermark(-1, global); err != nil {
		t.Fatal(err)
	}
	if err := d.SetWatermark(0, local); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "watermark.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Watermark(0, -1); got != global {
		t.Fatalf("document watermark = %+v", got)
	}
	if got := reopened.Watermark(0, 0); got != local {
		t.Fatalf("page watermark = %+v", got)
	}
}
