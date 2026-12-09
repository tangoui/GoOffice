package shell

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/xuri/excelize/v2"

	"gooffice/internal/core/pdf/atomicfile"
	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/widget"
)

var pdfExportFormats = []string{"纯文本摘要", "Markdown（给 AI）", "FDF（其他 PDF 软件可导入）", "Excel 表格"}

func pdfAnnotationSummary(items []pdfAnnotation, markdown bool) string {
	var entries []string
	for _, a := range items {
		row := fmt.Sprintf("第 %d 页 · %s · %s", a.page+1, pdfAnnotLabels[a.Type], a.Author)
		if markdown {
			row = "### " + row
		}
		if a.Contents != "" {
			label := "评论"
			if a.Type == "highlight" || a.Type == "underline" || a.Type == "strike" {
				label = "原文"
			}
			row += "\n  " + label + "：" + a.Contents
		}
		if a.Comment != "" {
			row += "\n  评论：" + a.Comment
		}
		entries = append(entries, row)
	}
	return strings.Join(entries, "\n\n")
}

func pdfAnnotationWorkbook(items []pdfAnnotation) ([]byte, error) {
	out := excelize.NewFile()
	defer out.Close()
	if err := out.SetSheetName("Sheet1", "批注"); err != nil {
		return nil, err
	}
	row := []any{"页码", "类型", "作者", "内容", "评论"}
	if err := out.SetSheetRow("批注", "A1", &row); err != nil {
		return nil, err
	}
	for i, a := range items {
		row := []any{a.page + 1, pdfAnnotLabels[a.Type], a.Author, a.Contents, a.Comment}
		if err := out.SetSheetRow("批注", fmt.Sprintf("A%d", i+2), &row); err != nil {
			return nil, err
		}
	}
	data, err := out.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func (s *Shell) drawPDFExport(c *ui.Context, v *pdfDocument) {
	if !v.exportOpen {
		return
	}
	if v.exportFormat == "" {
		v.exportFormat = pdfExportFormats[0]
	}
	format := v.exportFormat
	copyText := format == pdfExportFormats[0] || format == pdfExportFormats[1]
	ok := "保存"
	if copyText {
		ok = "复制"
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: "导出批注", OK: ok,
		Body: func(c *ui.Context, _ int) {
			ui.Row(c, func() {
				label(c, "格式", 13, s.palette().Ink2)
				ui.Select(c, &v.exportFormat, ui.Opts(pdfExportFormats...)).A11yLabel("导出格式")
			}, layout.Gap(8), layout.Middle(), layout.PadVH(10, 16))
			preview := pdfAnnotationSummary(v.annotations, format == pdfExportFormats[1])
			if preview == "" {
				preview = "（没有批注）"
			}
			ui.TextArea(c, &preview).A11yLabel("批注预览").ReadOnly().Layout(layout.H(240), layout.Margin(geom.VH(12, 16)))
		}, OnOK: func() bool {
			if copyText {
				c.Window().WriteClipboard(pdfAnnotationSummary(v.annotations, format == pdfExportFormats[1]))
				widget.Toast(fmt.Sprintf("已复制 %d 条批注", len(v.annotations)))
				return true
			}
			return s.savePDFAnnotationExport(v, format == pdfExportFormats[2])
		},
	}, &v.exportOpen)
}

func (s *Shell) savePDFAnnotationExport(v *pdfDocument, fdf bool) bool {
	if s.pdf.exportOutput == nil {
		return false
	}
	ext := ".xlsx"
	if fdf {
		ext = ".fdf"
	}
	d := s.ws.Active()
	name := strings.TrimSuffix(d.Title, filepath.Ext(d.Title)) + "-批注" + ext
	path, err := s.pdf.exportOutput(name, ext)
	if err != nil {
		s.pdfDialogError(err)
		return false
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	ctx := context.Background()
	var raw []byte
	if fdf {
		err = v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			raw, err = engine.ExportFDF(ctx, doc)
			return err
		})
	} else {
		raw, err = pdfAnnotationWorkbook(v.annotations)
	}
	if err == nil {
		err = atomicfile.Write(ctx, path, func(w io.Writer) error { _, err := w.Write(raw); return err })
	}
	if err != nil {
		widget.Toast(err.Error())
		return false
	}
	widget.Toast("已保存为 " + filepath.Base(path))
	return true
}
