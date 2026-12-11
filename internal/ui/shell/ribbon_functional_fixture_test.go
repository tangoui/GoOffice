package shell

import (
	"archive/zip"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/slideview"
)

func (a *ribbonAudit) preparePicture() {
	a.t.Helper()
	a.picture = filepath.Join(a.dir, "audit.png")
	f, err := os.Create(a.picture)
	if err != nil {
		a.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := range 24 {
		for x := range 32 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 140, A: 255})
		}
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		a.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		a.t.Fatal(err)
	}
	if a.kind == kind.DOC {
		model := docx.New()
		model.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Generated import source"}}})
		if err := model.Save(a.t.Context(), filepath.Join(a.dir, "source.docx")); err != nil {
			a.t.Fatal(err)
		}
	}
}

func (a *ribbonAudit) fixture(tab string) *Shell {
	a.t.Helper()
	s := newTestShell(a.t, a.kind)
	doc := s.ws.Active()
	picture, err := os.ReadFile(a.picture)
	if err != nil {
		a.t.Fatal(err)
	}
	record := func(event string) { s.tabTitles["audit:external"] += event + " " }
	s.opener = func(kind.Kind) ([]string, error) { record("open"); return nil, nil }
	s.pdf.pickImage = func() ([]byte, error) { return picture, nil }
	s.pdf.output = func(string, string, bool) (string, error) {
		record("save PDF")
		return filepath.Join(a.dir, "pictures.pdf"), nil
	}
	s.pptSave.attachments.pick = func(string) (string, error) { return a.picture, nil }
	s.xlsPickPictures = func(string) ([]string, error) { return []string{a.picture}, nil }
	s.xlsReadPicture = func() ([]byte, error) { return picture, nil }
	s.xlsWritePicture = func([]byte) error { record("copy image"); return nil }
	s.pptWindows.open = func(*workspace.Doc) { record("open window") }
	s.pptWindows.arrange = func(*workspace.Doc) { record("arrange windows") }
	s.pptWindows.arrangePPT = func(*workspace.Doc, string) { record("arrange PPT windows") }
	s.xlsArrangeAvailable = func() bool { return true }
	s.xlsArrangeWindows = func(xlsWindowLayout) { record("arrange sheets") }
	s.capture.source = func(context.Context, string) (image.Image, error) {
		return image.NewRGBA(image.Rect(0, 0, 32, 24)), nil
	}
	s.capture.excludeSource = s.capture.source
	s.docSave.attachmentPick = func() (string, error) { return a.picture, nil }
	s.docSave.objectPick = func() (string, error) { return filepath.Join(a.dir, "source.docx"), nil }
	s.docSave.importPick = s.docSave.objectPick
	s.docSave.mediaPick = func(bool) (string, error) { record("pick media"); return "", dialog.ErrCanceled }
	s.docSave.mergePick = func() (string, error) { record("pick merge source"); return "", dialog.ErrCanceled }

	switch a.kind {
	case kind.DOC:
		v := newWordDocument()
		doc.Payload = v
		e := v.editor
		e.Type("Alpha 中文審閱 audit text", time.Time{})
		e.Document.InsertParagraph(1, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Second paragraph: alpha and totals"}}})
		e.InsertTable(3, 3, true)
		e.Type("Table cell", time.Time{})
		tableSelection := e.Selection
		e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
		rel := e.Document.AddImage(picture, "png")
		img := &docx.Image{RelID: rel, WidthEMU: 457200, HeightEMU: 342900}
		e.InsertInline(img)
		v.insert.image = img
		if tab == "ribbon.tab.tableTools" || tab == "" {
			e.Selection = tableSelection
		} else {
			e.SetCaret(docview.Pos{Path: []int{0}}, false)
			e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, true)
		}
		if tab != "ribbon.tab.tableTools" && tab != "ribbon.tab.pictureTools" {
			e.FormatText(func(props *docx.RunProps) { props.Italic = true })
			e.FormatParagraphs(func(props *docx.ParaProps) { props.IndentLeftTwips = 360 })
		}
		s.wordClipboard.text = "Audit clipboard"
		e.MarkSaved()
	case kind.XLS:
		str := func(value string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: value}} }
		num := func(value float64) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: value}} }
		book := sheet.NewWorkbook()
		x := newXLSDocument(doc, book)
		doc.Payload = x
		if err := x.mutate(sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{
			{str("Product"), str("Price"), str("Count")},
			{str("Apple 中文"), num(9), num(3)},
			{str("Pear"), num(5), num(2)},
			{str("Apple 中文"), num(9), {Formula: "SUM(C2:C3)"}},
		}}); err != nil {
			a.t.Fatal(err)
		}
		ws, view := x.current()
		if err := view.GoTo(ws, "A1:C4"); err != nil {
			a.t.Fatal(err)
		}
		x.updateSelection()
		x.clip, err = x.buildClip(false)
		if err != nil {
			a.t.Fatal(err)
		}
		book.MarkSaved()
	case kind.PPT:
		p := pptx.New()
		v := newPPTDocument(p)
		doc.Payload = v
		p.AddSlide(nil, len(p.Slides))
		if !v.insertText("Alpha 中文 audit slide", false) {
			a.t.Fatal("could not seed a presentation text box")
		}
		v.edit = nil
		textID := v.view().Selected[0]
		img, err := v.current().AddPicture(picture, "audit.png", v.fraction(.62, .19, .2, .2))
		if err != nil {
			a.t.Fatal(err)
		}
		if !v.insertTable(2, 2) {
			a.t.Fatal("could not seed a presentation table")
		}
		tableID := v.view().Selected[0]
		v.view().Selected = []int{textID}
		switch tab {
		case "ribbon.tab.pictureTools":
			v.view().Selected = []int{img.ID}
		case "ribbon.tab.tableTools":
			v.view().Selected = []int{tableID}
		case "ribbon.tab.textTools", "":
			v.startText(textID, slideview.Point{}, false)
		}
		s.pptClipboard = pptClipboardState{shapes: []pptx.Shape{v.view().Shape(textID)}, slide: v.current()}
		v.current().Transition = &pptx.Transition{Kind: "fade", DurMs: 500}
		v.current().Touch()
	}
	doc.Zoom = 110
	doc.Dirty = false
	return s
}

func (s *Shell) closeRibbonAuditFixture() {
	for _, doc := range s.ws.Docs() {
		if x, ok := doc.Payload.(*xlsDocument); ok && x.book != nil {
			_ = x.book.Close()
		}
	}
}

func (a *ribbonAudit) snapshot(s *Shell) (map[string]uint32, error) {
	for _, tab := range s.ws.Docs() {
		if tab.Kind != a.kind {
			continue
		}
		path := filepath.Join(a.dir, "snapshot."+map[kind.Kind]string{kind.DOC: "docx", kind.XLS: "xlsx", kind.PPT: "pptx"}[a.kind])
		var err error
		switch view := tab.Payload.(type) {
		case *wordDocument:
			err = view.editor.Document.Save(a.t.Context(), path)
		case *xlsDocument:
			err = view.book.WriteCopy(a.t.Context(), path)
		case *pptDocument:
			err = view.p.Save(a.t.Context(), path)
		default:
			return nil, fmt.Errorf("missing generated %s document", a.kind.Label())
		}
		if err != nil {
			return nil, err
		}
		z, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		parts := make(map[string]uint32)
		for _, file := range z.File {
			if !strings.HasPrefix(file.Name, "docProps/") && file.Name != "xl/calcChain.xml" {
				parts[file.Name] = file.CRC32
			}
		}
		return parts, nil
	}
	return nil, nil
}

func ribbonAuditView(s *Shell, d *ui.Driver) string {
	tab := s.ws.Active()
	state := fmt.Sprintf("%s|%d|%v|%s|%s|%s|%t|%t|%t", tab.ID, tab.Zoom, s.flags, d.Clipboard(),
		s.wordClipboard.text, s.tabTitles["audit:external"], s.capture.open, s.capture.busy, s.macros.disabled)
	if v := s.activeDocument(); v != nil {
		state += fmt.Sprintf("|%v|%v|%v|%v|%d|%f|%f|%t", v.mode, v.wordViewFlags,
			v.editor.Selection, v.editor.CurrentFont(), v.page, v.scrollX, v.scrollY, v.selectionOpen)
		state += fmt.Sprintf("|%t|%v|%d|%d|%d", v.editor.PainterActive(), v.review.mode,
			v.review.commentID, v.review.revisionID, v.review.sources.mode)
	}
	if x := s.activeXLS(); x != nil {
		ws, v := x.current()
		state += fmt.Sprintf("|%s|%v|%t|%t|%t|%t|%t|%t|%t|%s|%t|%t", ws.Name(), v.Selection,
			v.hideGrid, v.showFormulas, v.eye, v.reading, x.hideFormulaBar, v.pageBreakPreview,
			x.shapeInsert.open, x.shapeInsert.preset, x.painter != nil, x.clip != nil)
		state += fmt.Sprintf("|%t|%v|%v|%v|%t", v.HideHeaders, v.precedentTrace, v.dependentTrace, v.invalidCells, v.showNotes)
	}
	if v := s.activePPT(); v != nil {
		state += fmt.Sprintf("|%d|%v|%d|%t|%t|%v|%t|%t|%t|%v", v.index, v.view().Selected, v.viewMode,
			v.hideNotes, v.fitWidth, v.flags, v.show != nil, v.brush != nil, v.edit != nil, v.home.mode)
		state += fmt.Sprintf("|%s|%t|%t|%t|%d|%v", v.home.align, v.home.intersect,
			!v.anim.transition.IsZero(), v.anim.preview.Active(d.Now()), v.anim.at, s.pptClipboard.shapes)
	}
	return state
}

func ribbonAuditDisabledReason(_ *Shell, control ribbonAuditControl, path []ribbonAuditStep) string {
	switch control.label {
	case i18n.T("sheet.parity.refreshAll"), i18n.T("sheet.parity.dataQuery"):
		return "样例工作簿没有外部查询"
	case i18n.T("sheet.unhide"):
		return "样例工作簿没有隐藏工作表"
	}
	if len(path) > 0 {
		return "当前样例与选区下菜单项标为禁用，需核对具体前置条件"
	}
	return "当前样例与选区下按钮标为禁用，需核对具体前置条件"
}

func (a *ribbonAudit) prepareContext(s *Shell, tab string, control ribbonAuditControl, path []ribbonAuditStep) {
	a.t.Helper()
	label := control.label
	if len(path) > 0 {
		label = path[len(path)-1].label
	}
	switch a.kind {
	case kind.DOC:
		v := s.activeDocument()
		if label == i18n.T("ribbon.toolbar.onePage") {
			v.wordViewFlags.twoPages = true
		}
		if control.action == "d:view:page" {
			v.mode = wordWeb
		}
		if tab == "ribbon.tab.review" {
			v.editor.AddComment("Audit", "Review example")
			v.editor.SetTrackChanges(true)
			v.editor.FormatText(func(p *docx.RunProps) { p.Bold = !p.Bold })
			v.editor.SetTrackChanges(false)
		}
	case kind.XLS:
		x := s.activeXLS()
		ws, view := x.current()
		position := ""
		switch {
		case control.action == "x:slicer":
			if err := x.mutate(sheet.InsertTable{Sheet: ws.Name(), Range: view.Primary()}); err != nil {
				a.t.Fatal(err)
			}
		case control.action == "x:evaluate-formula":
			position = "C4"
		case control.label == i18n.T("ribbon.toolbar.freezePanes"),
			tab == "ribbon.tab.page" && strings.Contains(label, "分页符"):
			position = "B3"
		}
		if position != "" {
			if err := view.GoTo(ws, position); err != nil {
				a.t.Fatal(err)
			}
			x.updateSelection()
		}
	case kind.PPT:
		v := s.activePPT()
		switch label {
		case "组合", "横向分布", "纵向分布", "相对于最后选中的对象":
			v.view().SelectAll()
		case "取消组合":
			v.view().SelectAll()
			v.view().Group()
		case "置于底层", "下移一层":
			objects := v.view().Shapes()
			v.view().Selected = []int{slideview.ShapeID(objects[len(objects)-1])}
		}
		if tab == "ribbon.tab.animations" {
			v.setAnimation(slideview.Effect{Kind: "entr", Preset: "1"})
		}
		if control.action == "p:view:normal" {
			v.viewMode = 2
		}
		if label == "相交选择" {
			v.home.intersect = false
		}
		if label == "相对于幻灯片" {
			v.home.align = "selected"
		}
		if label == "淡出" {
			v.current().Transition = &pptx.Transition{Kind: "push", DurMs: 500}
			v.current().Touch()
		}
	}
}

func TestRibbonFunctionalAuditRoundTrips(t *testing.T) {
	for _, k := range []kind.Kind{kind.DOC, kind.XLS, kind.PPT} {
		t.Run(k.Label(), func(t *testing.T) {
			a := &ribbonAudit{t: t, kind: k, dir: t.TempDir()}
			a.preparePicture()
			s := a.fixture("")
			defer s.closeRibbonAuditFixture()
			d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1920, Height: 900, Scale: .5, Accessibility: true})
			defer d.Runner().Close()
			d.Settle()
			switch k {
			case kind.DOC:
				v := s.activeDocument()
				v.editor.SetCaret(docview.Pos{Path: []int{0}}, false)
				v.editor.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, true)
				d.Settle()
				click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.bold"))
				path := filepath.Join(a.dir, "bold.docx")
				if err := v.editor.Document.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				model, err := docx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				run := model.Body[0].(*docx.Paragraph).Inlines[0].(*docx.Run)
				if run.Text != "Alpha" || !run.Props.Bold {
					t.Fatalf("reopened Word run = %+v", run)
				}
			case kind.XLS:
				click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
				click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.orientation"))
				click(t, d, a11y.RoleMenuItem, i18n.T("word.view.landscape"))
				path := filepath.Join(a.dir, "landscape.xlsx")
				if err := s.activeXLS().book.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				model, err := sheet.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				defer model.Close()
				if !model.ActiveSheet().PrintSettings().Landscape {
					t.Fatal("reopened sheet did not retain landscape orientation")
				}
			case kind.PPT:
				click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.transitions"))
				click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.push"))
				path := filepath.Join(a.dir, "transition.pptx")
				if err := s.activePPT().p.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				model, err := pptx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				if tr := model.Slides[0].Transition; tr == nil || tr.Kind != "push" {
					t.Fatalf("reopened slide transition = %+v", tr)
				}
			}
		})
	}
}
