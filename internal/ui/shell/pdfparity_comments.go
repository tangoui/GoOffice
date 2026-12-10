package shell

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) bindPDFAnnotationTransfer(app *tango.App, surface *tango.Surface) {
	s.pdf.pickAnnotations = func() ([]string, error) {
		return dialog.Open(app, dialog.FileOptions{Parent: surface, Title: i18n.T("pdf.parity.importAnnotations"),
			Filters: []dialog.FileFilter{{Name: i18n.T("pdf.parity.annotationFiles"), Patterns: []string{"*.json", "*.fdf", "*.xfdf"}}}})
	}
}

func (s *Shell) registerPDFAnnotationManagement(add func(command.Command)) {
	add(command.Command{ID: "pd:annot-manage", Label: i18n.T("pdf.parity.annotations"), Enabled: s.pdfEditable,
		Run: func(string) { s.showPDFAnnotationFilters(s.activePDF()) }})
}

func (s *Shell) showPDFAnnotationFilters(v *pdfDocument) {
	s.flags["pdfSide"] = true
	v.SideTab = 2
	s.loadPDFAnnots(v)
}

func (s *Shell) openPDFAnnotationManagement(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil || v.fixed != nil {
		return false
	}
	var items []widget.MenuItem
	switch title {
	case i18n.T("pdf.dropdown.annotates"):
		items = []widget.MenuItem{
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.highlight2", "hl", "tool:hl"),
			{Label: i18n.T("pdf.dropdown.areaHighlight"), Icon: "hl", Run: func() { s.setPDFTool(v, "areaHighlight") }},
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.pen", "pen", "tool:pen"),
			s.pdfRibbonMenuAction(c, "pdf.parity.typewriter", "text", "pd:typewriter"),
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.textBox", "textbox", "tool:text"),
			{Label: i18n.T("ribbon.toolbar.shapes"), Icon: "shape", Sub: s.pdfShapeMenu},
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.stickyNote", "note", "tool:note"),
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.underline", "ul", "tool:ul"),
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.strikethrough", "strike", "tool:st"),
		}
	case i18n.T("pdf.parity.annotations"):
		items = []widget.MenuItem{
			s.pdfRibbonMenuAction(c, "ribbon.toolbar.showComments", "eye", "pd:showann"),
			{Label: i18n.T("pdf.parity.filterAnnotations"), Icon: "filter", Run: func() { s.showPDFAnnotationFilters(v) }},
			{Label: i18n.T("ribbon.toolbar.exportComments"), Icon: "share", Run: func() {
				s.loadPDFAnnots(v)
				v.exportOpen = true
			}},
			{Label: i18n.T("pdf.parity.importAnnotations"), Icon: "open", Disabled: s.pdf.pickAnnotations == nil, Run: func() { s.importPDFAnnotationTransfer(v) }},
			{Separator: true},
			{Label: i18n.T("pdf.parity.exportAnnotationTransfer"), Disabled: s.pdf.exportOutput == nil, Run: func() { s.exportPDFAnnotationTransfer(v) }},
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) importPDFAnnotationTransfer(v *pdfDocument) {
	paths, err := s.pdf.pickAnnotations()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	f, err := os.Open(paths[0])
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	defer f.Close()
	if s.runPDFRewrite(v, i18n.T("pdf.parity.importAnnotations"), false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
		switch strings.ToLower(filepath.Ext(paths[0])) {
		case ".fdf":
			return engine.ImportFDF(ctx, doc, f)
		case ".xfdf":
			return engine.ImportXFDF(ctx, doc, f)
		default:
			return engine.ImportAnnotationTransfer(ctx, doc, f)
		}
	}) {
		s.showPDFAnnotationFilters(v)
	}
}

func (s *Shell) exportPDFAnnotationTransfer(v *pdfDocument) {
	title := s.ws.Active().Title
	path, err := s.pdf.exportOutput(strings.TrimSuffix(title, filepath.Ext(title))+"-annotations.json", ".json")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		path += ".json"
	}
	ctx := context.Background()
	err = v.Session.WithDoc(func(doc engine.Doc) error {
		return atomicfile.Write(ctx, path, func(w io.Writer) error { return engine.ExportAnnotationTransfer(ctx, doc, w) })
	})
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	widget.Toast(i18n.T("shell.ai.savedAs") + filepath.Base(path))
}
