package layout

// BodyRotation returns the direction of the page's logical body coordinate
// system. Page bands always use the physical page coordinates.
func (p Page) BodyRotation() int {
	switch p.TextDirection {
	case "tbRl", "tbRlV", "lrTbV":
		return 1
	case "btLr", "tbLrV":
		return -1
	}
	return 0
}

func (p Page) bodyFlowSize() Size {
	width := max(1, p.Size.W-p.Margins.Left-p.Margins.Right)
	height := max(1, p.Size.H-p.Margins.Top-p.Margins.Bottom-p.noteHeight)
	if p.BodyRotation() != 0 {
		return Size{W: height, H: width}
	}
	return Size{W: width, H: height}
}

func (p Page) BodyDisplayPoint(x, y float64) (float64, float64) {
	left, top := p.Margins.Left, p.Margins.Top
	switch p.BodyRotation() {
	case 1:
		return p.Size.W - p.Margins.Right - (y - top), top + (x - left)
	case -1:
		return left + (y - top), p.Size.H - p.Margins.Bottom - p.noteHeight - (x - left)
	}
	return x, y
}

func (p Page) BodyLogicalPoint(x, y float64) (float64, float64) {
	left, top := p.Margins.Left, p.Margins.Top
	switch p.BodyRotation() {
	case 1:
		return left + (y - top), top + p.Size.W - p.Margins.Right - x
	case -1:
		return left + p.Size.H - p.Margins.Bottom - p.noteHeight - y, top + (x - left)
	}
	return x, y
}

func (p Page) BodyDisplayRect(rect Rect) Rect {
	x1, y1 := p.BodyDisplayPoint(rect.X, rect.Y)
	x2, y2 := p.BodyDisplayPoint(rect.X+rect.W, rect.Y+rect.H)
	return Rect{X: min(x1, x2), Y: min(y1, y2), W: max(x1, x2) - min(x1, x2), H: max(y1, y2) - min(y1, y2)}
}
