package shell

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSHomeDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, view := x.current()
	if err := x.setCellInput(ws.Name(), sheet.Ref{}, "=1+2"); err != nil {
		t.Fatal(err)
	}
	clip, err := x.buildClip(false)
	if err != nil {
		t.Fatal(err)
	}
	x.clip = clip
	d.SetClipboard(clip.tsv)
	if err := view.GoTo(ws, "C3"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleButton, "粘贴")
	click(t, d, a11y.RoleMenuItem, "粘贴数值")
	if got := ws.Cell(2, 2); got.Formula != "" || got.Value.Num != 3 {
		t.Fatalf("paste values = %+v", got)
	}
	click(t, d, a11y.RoleButton, "冻结窗格")
	click(t, d, a11y.RoleMenuItem, "冻结行")
	if rows, cols := ws.Freeze(); rows != 2 || cols != 0 {
		t.Fatalf("freeze row = %d,%d", rows, cols)
	}
	click(t, d, a11y.RoleButton, "文字方向")
	click(t, d, a11y.RoleMenuItem, "设置单元格格式…")
	if !x.format.open {
		t.Fatal("the alignment dialog did not open")
	}
}

func TestXLSCopyPastePicture(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, view := x.current()
	if err := x.setCellInput(ws.Name(), sheet.Ref{}, "Sample"); err != nil {
		t.Fatal(err)
	}
	var clipboard []byte
	s.xlsWritePicture = func(data []byte) error { clipboard = data; return nil }
	s.xlsReadPicture = func() ([]byte, error) { return clipboard, nil }
	click(t, d, a11y.RoleButton, "复制")
	click(t, d, a11y.RoleMenuItem, "复制为图片")
	if cfg, err := png.DecodeConfig(bytes.NewReader(clipboard)); err != nil || cfg.Width < 30 || cfg.Height < 12 {
		t.Fatalf("invalid clipboard image: %+v, %v", cfg, err)
	}
	if err := view.GoTo(ws, "C3"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleButton, "粘贴")
	click(t, d, a11y.RoleMenuItem, "粘贴为图片")
	pictures := x.book.DrawingObjects(ws.Name())
	position := sheet.Ref{Row: 2, Col: 2}
	if len(pictures) != 1 || pictures[0].Anchor != position {
		t.Fatalf("pasted images = %+v", pictures)
	}
}
