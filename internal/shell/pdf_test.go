package shell

import (
	"context"
	"image"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"gooffice/internal/kind"
	"gooffice/internal/pdf/engine"
)

func pdfFixture(name string) string { return filepath.Join("..", "pdf", "testdata", name+".pdf") }

func TestOpenEncryptedPrompts(t *testing.T) {
	s := newTestShell(t, kind.Home)
	driver := driverFor(s)
	s.OpenPaths([]string{pdfFixture("encrypted")})
	driver.Settle()
	if _, ok := driver.A11yFind(a11y.RoleDialog, "输入密码"); !ok || len(s.ws.Docs()) != 1 {
		t.Fatal("encrypted document should prompt before opening a tab")
	}
	click(t, driver, a11y.RoleButton, "取消")
	if len(s.ws.Docs()) != 1 {
		t.Fatal("cancel opened a document tab")
	}
	s.OpenPaths([]string{pdfFixture("encrypted")})
	driver.Settle()
	s.pdf.password = "incorrect"
	click(t, driver, a11y.RoleButton, "打开")
	if !s.pdf.passwordOpen || len(s.ws.Docs()) != 1 {
		t.Fatal("incorrect password should leave the prompt open")
	}
	s.pdf.password = "1234"
	click(t, driver, a11y.RoleButton, "打开")
	if s.pdf.passwordOpen || s.activePDF() == nil || len(s.ws.Docs()) != 2 {
		t.Fatal("valid password did not open the document")
	}
}

func TestRenderOnlySettledPages(t *testing.T) {
	calls := make(chan int, 100)
	var q pdfRenderQueue
	defer q.stop()
	for i := range 50 {
		q.request(50*time.Millisecond, []int{i, i + 1, i + 2}, func(_ context.Context, page int) {
			calls <- page
		})
	}
	var got []int
	limit := time.NewTimer(250 * time.Millisecond)
	defer limit.Stop()
	for {
		select {
		case n := <-calls:
			got = append(got, n)
		case <-limit.C:
			if !reflect.DeepEqual(got, []int{49, 50, 51}) {
				t.Fatalf("rendered pages = %v", got)
			}
			return
		}
	}
}

func TestZoomHugePage(t *testing.T) {
	e, err := sharedPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := e.Open(t.Context(), pdfFixture("big"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	var img *image.RGBA
	img, err = doc.Render(t.Context(), 0, 4, engine.RenderOpt{MaxPixels: pdfMaxPixels})
	if err != nil || img.Bounds().Dx()*img.Bounds().Dy() > pdfMaxPixels {
		t.Fatalf("huge page rendered outside the image budget: %v", err)
	}
}

func TestStatusPageTracksScroll(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	d := driverFor(s)
	if _, ok := d.FindText("页面 1 / 3"); !ok {
		t.Fatal("first page not in status bar")
	}
	d.Scroll(geom.Pt(650, 500), 900)
	d.Settle()
	if _, ok := d.FindText("页面 2 / 3"); !ok {
		t.Fatal("status did not track the visible page")
	}
}

func TestThumbDragReorders(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	s.movePDFThumbs(v, 0, 3)
	text, err := v.Session.Doc().Text(t.Context(), 2)
	if err != nil || !strings.Contains(string(text.Runes), "page 1") || !s.ws.Active().Dirty {
		t.Fatalf("last page = %q, error = %v, dirty = %v", string(text.Runes), err, s.ws.Active().Dirty)
	}
}

func TestThumbMultiSelectRotate(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	v.SelectPage(0, true, false)
	v.SelectPage(2, true, false)
	s.rotatePDFPages(v, 90)
	if !reflect.DeepEqual(v.Rotations, []int{90, 0, 90}) {
		t.Fatalf("rotations = %v", v.Rotations)
	}
}

func TestOutlineJumps(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("outline")})
	v := s.activePDF()
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "目录")
	if len(v.Outline) < 1 {
		t.Fatal("fixture has no outline")
	}
	entry := v.Outline[0]
	if len(entry.Children) > 0 {
		entry = entry.Children[0]
	}
	click(t, d, a11y.RoleButton, entry.Title)
	if v.Current != entry.Page {
		t.Fatalf("current page = %d, want %d", v.Current, entry.Page)
	}
}

func TestFindNextPrev(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	s.findPDF(v, "GoOffice")
	if len(v.Hits) != 3 || v.Hit != 0 {
		t.Fatalf("find returned %+v at %d", v.Hits, v.Hit)
	}
	v.StepHit(-1)
	if v.Hit != 2 {
		t.Fatalf("previous = %d", v.Hit)
	}
	v.StepHit(1)
	if v.Hit != 0 {
		t.Fatalf("next = %d", v.Hit)
	}
}

func TestSelectAndCopy(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{pdfFixture("simple")})
	v := s.activePDF()
	page := s.pdfPageText(v, 0)
	v.SelectText(0, page, page.Boxes[0].Min, page.Boxes[3].Max)
	var clipboard string
	copyPDFSelection(v, func(text string) { clipboard = text })
	if clipboard != "This" || len(v.Selection.Rects) != 1 {
		t.Fatalf("selection copied %q, boxes = %v", clipboard, v.Selection.Rects)
	}
}
