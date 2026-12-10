package layout

import "onepage-office/internal/core/ooxml/docx"

func (p *paginator) placeDropCap(para *docx.Paragraph, path []int) {
	x, width := p.columnGeometry()
	m := p.material(para, width, false)
	if p.y > p.page().Margins.Top && (para.Props.PageBreakBefore || m.box.Height > p.room()) {
		p.advance("page")
		x, width = p.columnGeometry()
		m = p.material(para, width, false)
	}
	box := m.box
	box.Path, box.X, box.Y = path, x, p.y
	box.SuppressLineNumbers = true
	box.DropCap = para.Props.DropCap == "drop"
	if len(box.Lines) != 0 {
		box.Width = min(width/2, box.Lines[0].Width)
	}
	if box.DropCap {
		p.floats = append(p.floats, capExclusion(box, x))
	} else {
		box.X = max(0, x-box.Width-4)
	}
	p.page().Body = append(p.page().Body, box)
}

func capExclusion(box ParaBox, left float64) ImageBox {
	return ImageBox{Frame: Rect{X: box.X - left, Y: box.Y, W: box.Width, H: box.Height}, Wrap: "square"}
}
