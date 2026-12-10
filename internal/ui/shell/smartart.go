package shell

import (
	"fmt"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/widget"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
)

type smartArtEditor struct {
	open   bool
	labels []smartart.Text
	values []string
	err    string
}

func newSmartArtEditor(diagram *smartart.Diagram) smartArtEditor {
	labels := diagram.Text()
	d := smartArtEditor{open: len(labels) != 0, labels: labels, values: make([]string, len(labels))}
	for i, label := range labels {
		d.values[i] = label.Value
	}
	return d
}

func (d *smartArtEditor) changed() bool {
	for i, label := range d.labels {
		if label.Value != d.values[i] {
			return true
		}
	}
	return false
}

func (s *Shell) drawSmartArtEditor(c *ui.Context, editor *smartArtEditor, apply func([]string) error) {
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("word.smartart.editSmartartText"), Width: 460, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		ui.Column(c, func() {
			ui.Scroll(c, func() {
				for i, item := range editor.labels {
					ui.Key(c, i, func() {
						field := fmt.Sprintf(i18n.T("shell.smartart.text"), i+1)
						ui.Row(c, func() {
							label(c, field, 12, p.Ink2).Layout(layout.W(48))
							ui.TextArea(c, &editor.values[i]).A11yLabel(field).Layout(layout.Grow(1), layout.H(52))
						}, layout.Padding(geom.Insets{Left: float32(min(8, item.Level)) * 12}), layout.Gap(8), layout.Middle())
					})
				}
			}, layout.Gap(7), layout.H(float32(min(len(editor.labels)*59, 286))))
			if editor.err != "" {
				label(c, editor.err, 12, p.Err)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, OnOK: func() bool {
		if editor.changed() {
			if err := apply(editor.values); err != nil {
				editor.err = err.Error()
				return false
			}
		}
		return true
	}}, &editor.open)
}

type pptSmartArtEditor struct {
	editor smartArtEditor
	slide  *pptx.Slide
	id     int
}

func (v *pptDocument) smartArtFrame(id int) *pptx.GraphicFrame {
	frame, _ := v.view().Shape(id).(*pptx.GraphicFrame)
	if frame == nil || frame.SmartArt == nil || len(frame.SmartArt.Text()) == 0 {
		return nil
	}
	return frame
}

func (v *pptDocument) openSmartArtEditor(id int) bool {
	frame := v.smartArtFrame(id)
	if frame == nil {
		return false
	}
	v.smartArt = pptSmartArtEditor{newSmartArtEditor(frame.SmartArt), v.current(), id}
	return true
}

func (s *Shell) drawPPTSmartArtEditor(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d := &v.smartArt
	if !d.editor.open {
		return
	}
	s.drawSmartArtEditor(c, &d.editor, func(values []string) error {
		if d.slide != v.current() {
			return i18n.Error("shell.smartart.theSlideContainingTheSmartartHasChanged")
		}
		frame := v.smartArtFrame(d.id)
		if frame == nil {
			return i18n.Error("docview.theSmartartNoLongerExists")
		}
		view := v.view()
		view.Checkpoint()
		if err := d.slide.EditSmartArt(frame, values); err != nil {
			return err
		}
		v.changed(tab)
		return nil
	})
}
