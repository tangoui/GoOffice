package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/ooxml/pptx"
	wordlayout "onepage-office/internal/ui/layout"
)

func drawAccessibleWordBoxes(c *ui.Context, boxes []wordlayout.Box, scale float32) {
	for _, box := range boxes {
		switch box := box.(type) {
		case wordlayout.ParaBox:
			if len(box.Lines) == 0 {
				continue
			}
			runes := []rune((wordlayout.Para{Runs: box.Runs}).Text())
			start := min(len(runes), box.Lines[0].Start)
			end := min(len(runes), box.Lines[len(box.Lines)-1].End)
			name := strings.TrimSpace(string(runes[start:end]))
			if name == "" {
				continue
			}
			if label := box.Lines[0].Label; label != nil && start == 0 {
				// List markers belong to the paragraph's meaning, even though the layout
				// draws them in the preceding column.
				var marker strings.Builder
				for _, g := range label.Glyphs {
					marker.WriteRune(g.Rune)
				}
				if marker.Len() > 0 {
					name = marker.String() + " " + name
				}
			}
			ui.Div(c, layout.Abs(float32(box.X)*scale, float32(box.Y)*scale, layout.Unset, layout.Unset),
				layout.Size(max(1, float32(box.Width)*scale), max(1, float32(box.Height)*scale))).Semantics(a11y.RoleParagraph, name)
		case wordlayout.TableBox:
			for _, cell := range box.Cells {
				drawAccessibleWordBoxes(c, cell.Content, scale)
			}
		case wordlayout.TextBoxBox:
			drawAccessibleWordBoxes(c, box.Content, scale)
		}
	}
}

func drawAccessibleSlideText(c *ui.Context, shapes []pptx.Shape) {
	addText := func(text string) {
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				ui.Div(c, layout.Size(1, 1)).Semantics(a11y.RoleParagraph, line)
			}
		}
	}
	for _, shape := range shapes {
		switch shape := shape.(type) {
		case *pptx.SpShape:
			addText(shape.Text.PlainText())
			if shape.Equation != nil {
				addText(shape.Equation.Text)
			}
		case *pptx.Group:
			drawAccessibleSlideText(c, shape.Shapes)
		case *pptx.GraphicFrame:
			if shape.Attachment != nil {
				addText(shape.Attachment.Name)
			}
			if shape.SmartArt != nil {
				for _, item := range shape.SmartArt.Text() {
					addText(item.Value)
				}
			}
			if shape.Table != nil {
				for _, row := range shape.Table.Rows {
					for _, cell := range row.Cells {
						addText(cell.Text.PlainText())
					}
				}
			}
		}
	}
}
