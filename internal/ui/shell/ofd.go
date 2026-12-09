package shell

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/sys/dialog"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/ofd"
	"gooffice/internal/core/pdf/cache"
	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/pdfview"
	"gooffice/internal/ui/widget"
)

func (s *Shell) bindOFDOutput(app *tango.App, surface *tango.Surface) {
	s.ofdOutput = func(name string) (string, error) {
		return dialog.Save(app, dialog.FileOptions{
			Parent: surface, Title: "导出为 OFD", Filename: name, CanCreateDirs: true,
			Filters: []dialog.FileFilter{{Name: "OFD 版式文档", Patterns: []string{"*.ofd"}}},
		})
	}
}

func loadFixedLayout(path, password string, quick bool) (*pdfDocument, error) {
	if extension(path) != ".ofd" {
		return loadPDF(path, password, quick)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	doc, err := ofd.Open(path)
	if err != nil {
		return nil, err
	}
	session := pdfview.OpenReadOnly(doc)
	view := &pdfDocument{
		View:  pdfview.View{Session: session},
		bytes: info.Size(), fixed: doc,
		renderer: pdfRenderer{previous: make(map[int]cache.Key)},
	}
	if err := view.LoadPages(); err != nil {
		_ = session.Close()
		return nil, err
	}
	return view, nil
}

func (s *Shell) pdfEditable() bool {
	view := s.activePDF()
	return view != nil && view.fixed == nil
}

func (s *Shell) exportOFDAsPDF(v *pdfDocument) {
	if v.fixed == nil || s.pdf.output == nil {
		return
	}
	title := s.ws.Active().Title
	name := strings.TrimSuffix(title, filepath.Ext(title)) + ".pdf"
	target, err := s.pdf.output("导出为 PDF", name, false)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if extension(target) != ".pdf" {
		target += ".pdf"
	}
	s.exportFixedLayout(v, target, "PDF", func(doc engine.Doc, path string) error {
		return doc.Save(context.Background(), path)
	})
}

func (s *Shell) exportPDFAsOFD(v *pdfDocument) {
	if v.fixed != nil || s.ofdOutput == nil {
		return
	}
	access := v.Session.Security()
	if access.Encrypted && (!access.Copy || !access.Print) {
		widget.Toast("此文档的权限限制禁止转换为 OFD")
		return
	}
	title := s.ws.Active().Title
	name := strings.TrimSuffix(title, filepath.Ext(title)) + ".ofd"
	target, err := s.ofdOutput(name)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if extension(target) != ".ofd" {
		target += ".ofd"
	}
	s.exportFixedLayout(v, target, "OFD", func(doc engine.Doc, path string) error {
		access := engine.SecurityOf(doc)
		if access.Encrypted && (!access.Copy || !access.Print) {
			return fmt.Errorf("此文档的权限限制禁止转换为 OFD")
		}
		return ofd.FromPDF(context.Background(), path, doc)
	})
}

func (s *Shell) exportFixedLayout(v *pdfDocument, target, format string, convert func(engine.Doc, string) error) {
	destination, err := filepath.Abs(target)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if s.ws.FindPath(destination) != nil {
		widget.Toast("该文件已在标签中打开")
		return
	}
	if current, err := os.Stat(s.ws.Active().Path); err == nil {
		if existing, err := os.Stat(destination); err == nil && os.SameFile(current, existing) {
			widget.Toast("请选择其他保存位置")
			return
		}
	}
	if v.exporting {
		widget.Toast("正在导出")
		return
	}
	v.exporting = true
	work := func() {
		err := v.Session.WithDoc(func(doc engine.Doc) error { return convert(doc, destination) })
		finish := func() {
			v.exporting = false
			if err != nil {
				widget.Toast("导出失败：" + err.Error())
			} else {
				widget.Toast("已导出 " + format)
			}
		}
		if s.pdf.post != nil {
			s.pdf.post(finish)
		} else {
			finish()
		}
	}
	if s.pdf.post != nil {
		widget.Toast("正在导出 " + format)
		go work()
	} else {
		work()
	}
}

func ofdStatus(doc *ofd.Document) string {
	signatures := doc.Signatures()
	if len(signatures) == 0 {
		return "OFD · 只读"
	}
	var valid, invalid, pending int
	for _, signature := range signatures {
		switch signature.Status {
		case ofd.SignatureValid:
			valid++
		case ofd.SignatureInvalid:
			invalid++
		default:
			pending++
		}
	}
	switch {
	case invalid > 0:
		return fmt.Sprintf("OFD · 只读 · %d 个电子签章校验失败", invalid)
	case pending > 0:
		return fmt.Sprintf("OFD · 只读 · %d 个电子签章无法校验", pending)
	default:
		return fmt.Sprintf("OFD · 只读 · %d 个电子签章完整性通过", valid)
	}
}

func (s *Shell) drawOFDSignatures(c *ui.Context, doc *ofd.Document) {
	signatures := doc.Signatures()
	if len(signatures) == 0 {
		return
	}
	p := s.palette()
	label(c, "电子签章", 11.5, p.Ink3).Layout(layout.PadSE(10, 12, 12))
	ui.Scroll(c, func() {
		for i, sign := range signatures {
			name := sign.Signer
			if name == "" {
				name = fmt.Sprintf("签章 %d", i+1)
			}
			status := "暂无法验证"
			switch sign.Status {
			case ofd.SignatureValid:
				status = "签名与文件摘要一致"
			case ofd.SignatureInvalid:
				status = "完整性校验失败"
			}
			label(c, name, 12, p.Ink).Ellipsis()
			label(c, status, 11.5, p.Ink3).Ellipsis()
		}
	}, layout.PadVH(8, 12), layout.Gap(5), layout.Grow(1), layout.MinH(0))
}
