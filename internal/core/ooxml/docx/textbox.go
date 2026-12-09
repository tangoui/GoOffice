package docx

import (
	"fmt"
	"strconv"
	"strings"

	"gooffice/internal/core/ooxml/xmlx"
)

const vml = "urn:schemas-microsoft-com:vml"

func (d *Document) readTextBox(parent *xmlx.Node, state nodeState) *TextBox {
	content := descendant(parent, d.words.word, "txbxContent")
	if content == nil {
		return nil
	}
	b := &TextBox{Blocks: d.readBlocks(content, state.part), state: state}
	place := parent.Child(d.words.placement, "anchor")
	if place == nil {
		place = parent.Child(d.words.placement, "inline")
	}
	if place != nil {
		ext := place.Child(d.words.placement, "extent")
		b.WidthEMU, b.HeightEMU = ext.Int64("", "cx"), ext.Int64("", "cy")
		b.OffsetXEMU = textInt(place.Child(d.words.placement, "positionH").Child(d.words.placement, "posOffset"))
		b.OffsetYEMU = textInt(place.Child(d.words.placement, "positionV").Child(d.words.placement, "posOffset"))
		return b
	}
	shape := descendant(parent, vml, "rect")
	if shape == nil {
		shape = descendant(parent, vml, "shape")
	}
	for _, pair := range strings.Split(shape.Get("", "style"), ";") {
		key, value, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "width":
			b.WidthEMU = vmlLength(value)
		case "height":
			b.HeightEMU = vmlLength(value)
		case "margin-left", "left":
			b.OffsetXEMU = vmlLength(value)
		case "margin-top", "top":
			b.OffsetYEMU = vmlLength(value)
		}
	}
	box := descendant(parent, vml, "textbox")
	b.Vertical = strings.Contains(box.Get("", "style"), "mso-layout-flow-alt:vertical")
	return b
}

func vmlLength(s string) int64 {
	s = strings.TrimSpace(s)
	for _, unit := range []struct {
		suffix string
		emu    float64
	}{
		{"pt", 12700}, {"in", 914400}, {"cm", 360000}, {"mm", 36000}, {"px", 9525},
	} {
		if value, ok := strings.CutSuffix(s, unit.suffix); ok {
			n, err := strconv.ParseFloat(value, 64)
			if err == nil {
				return int64(n * unit.emu)
			}
		}
	}
	return 0
}

func (d *Document) writeTextBox(parent *xmlx.Node, box *TextBox) xmlx.Node {
	if box.state.source != nil {
		source := *box.state.source
		return d.replaceTextBoxContent(source, box.Blocks)
	}
	run := d.node(parent, "r")
	pict := d.node(&run, "pict")
	rect := xmlx.NewElement(&pict, vml, "v", "rect")
	style := fmt.Sprintf("position:absolute;margin-left:%gpt;margin-top:%gpt;width:%gpt;height:%gpt",
		float64(box.OffsetXEMU)/12700, float64(box.OffsetYEMU)/12700, float64(box.WidthEMU)/12700, float64(box.HeightEMU)/12700)
	rect.SetAttr("", "", "style", style)
	textbox := xmlx.NewElement(&rect, vml, "v", "textbox")
	if box.Vertical {
		textbox.SetAttr("", "", "style", "mso-layout-flow-alt:vertical")
	}
	content := d.node(&textbox, "txbxContent")
	textbox.Children = append(textbox.Children, d.writeBlocks(&content, box.Blocks))
	rect.Children = append(rect.Children, textbox)
	pict.Children = append(pict.Children, rect)
	run.Children = append(run.Children, pict)
	return run
}

func (d *Document) replaceTextBoxContent(source xmlx.Node, blocks []Block) xmlx.Node {
	if source.Is(d.words.word, "txbxContent") {
		return d.writeBlocks(&source, blocks)
	}
	for i := range source.Children {
		child := &source.Children[i]
		if descendant(child, d.words.word, "txbxContent") != nil {
			replaceChild(&source, child, d.replaceTextBoxContent(*child, blocks))
			break
		}
	}
	return source
}
