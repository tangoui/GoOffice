package shell

import (
	"image/color"
	"io"
	"os"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
	"onepage-office/internal/ui/widget"
)

const maxWordAttachment = 64 << 20

func (s *Shell) drawWordAttachments(c *ui.Context, v *wordDocument) {
	if !v.attachmentOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("doc.parity.attachment"), Width: 460, Centered: true, NoCancel: true, OK: i18n.T("shell.commands.close"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if ui.Button(c, i18n.T("doc.parity.addAttachment")).Disabled(v.editor.Document.Settings.ReadOnly || s.docSave.attachmentPick == nil).Clicked() {
					s.insertWordFile(v, s.docSave.attachmentPick, v.editor.Document.AddAttachment, "doc.parity.attachmentReadError")
				}
				for idx, entry := range v.editor.Document.Attachments() {
					ui.Key(c, idx, func() {
						ui.Row(c, func() {
							ui.Text(c, entry.Name).Ellipsis().Layout(uilayout.Grow(1), uilayout.MinW(0))
							if isWordMedia(entry.Name) && ui.Button(c, i18n.T("doc.parity.playMedia")).Text().Disabled(s.docSave.mediaOpen == nil).Clicked() {
								s.playWordMedia(v, entry)
							}
							if ui.Button(c, i18n.T("word.save.saveAs")).Text().Disabled(s.docSave.attachmentSave == nil).Clicked() {
								s.extractWordAttachment(v, entry)
							}
						}, uilayout.Middle(), uilayout.Gap(8))
					})
				}
			}, uilayout.Pad(16), uilayout.Gap(8))
		},
	}, &v.attachmentOpen)
}

func (s *Shell) insertWordFile(v *wordDocument, pick func() (string, error), embed func(string, []byte) (*docx.Attachment, error), failureKey string) {
	if pick == nil {
		return
	}
	name, err := pick()
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	f, err := os.Open(name)
	if err != nil {
		widget.Toast(i18n.T(failureKey))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxWordAttachment+1))
	if err != nil || len(data) > maxWordAttachment {
		widget.Toast(i18n.T(failureKey))
		return
	}
	entry, err := embed(filepath.Base(name), data)
	if err != nil {
		widget.Toast(i18n.T(failureKey))
		return
	}
	v.editor.InsertInline(entry)
	s.wordChanged(v)
}

func (s *Shell) extractWordAttachment(v *wordDocument, entry *docx.Attachment) {
	data, err := v.editor.Document.AttachmentData(entry)
	if err != nil {
		widget.Toast(i18n.T("doc.parity.attachmentReadError"))
		return
	}
	name, err := s.docSave.attachmentSave(entry.Name)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if os.WriteFile(name, data, 0600) != nil {
		widget.Toast(i18n.T("doc.parity.attachmentWriteError"))
	}
}

func (p wordPainter) attachmentBadge(run layout.Run, span layout.Span, x, y float32, line layout.Line) {
	r := geom.R(x+float32(span.X)*p.scale, y+float32(line.Ascent-16)*p.scale, float32(span.Width)*p.scale, 17*p.scale)
	p.list.Fill(r, geom.Rad(2), wordColor("ECF2FB", color.NRGBA{}))
	p.list.Clip(r, geom.Rad(0))
	name := run.Attachment.Name
	style, _ := docTextStyle(run.Font, 10*float64(p.scale), docScript([]rune(name), run.Font))
	shaped := text.Shape(name, style, text.Options{NoWrap: true})
	p.list.Glyphs(geom.Pt(r.X+4*p.scale, r.Y+2*p.scale), shaped.Glyphs, wordColor("334155", p.ink))
	p.list.Pop()
}
