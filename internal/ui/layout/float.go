package layout

import (
	"math"

	"onepage-office/internal/core/ooxml/docx"
)

const emuPerPoint = 12700

type ImageBox struct {
	Frame Rect
	Image *docx.Image
	Path  []int
	Wrap  string
}

type anchorGeometry struct {
	page, margin Rect // Relative to the paragraph being laid out.
}

func (b *ImageBox) position(width float64, fields fieldContext) {
	x, y := b.Image.AnchorX, b.Image.AnchorY
	xOff := float64(b.Image.OffsetXEMU) / emuPerPoint
	yOff := float64(b.Image.OffsetYEMU) / emuPerPoint
	b.Frame.X = max(0, min(width-b.Frame.W, xOff))
	b.Frame.Y = yOff
	if fields.anchor == nil {
		if x.Align != "" {
			b.Frame.X = anchoredPosition(x, 0, width, b.Frame.W, xOff, fields.page)
		}
		return
	}
	page, margin := fields.anchor.page, fields.anchor.margin
	x0, x1 := 0.0, width
	y0, y1 := 0.0, 0.0
	switch x.RelativeTo {
	case "page":
		x0, x1 = page.X, page.X+page.W
	case "margin":
		x0, x1 = margin.X, margin.X+margin.W
	case "leftMargin":
		x0, x1 = page.X, margin.X
	case "rightMargin":
		x0, x1 = margin.X+margin.W, page.X+page.W
	case "insideMargin", "outsideMargin":
		if (fields.page%2 != 0) == (x.RelativeTo == "insideMargin") {
			x0, x1 = page.X, margin.X
		} else {
			x0, x1 = margin.X+margin.W, page.X+page.W
		}
	}
	switch y.RelativeTo {
	case "page":
		y0, y1 = page.Y, page.Y+page.H
	case "margin":
		y0, y1 = margin.Y, margin.Y+margin.H
	case "topMargin", "insideMargin":
		y0, y1 = page.Y, margin.Y
	case "bottomMargin", "outsideMargin":
		y0, y1 = margin.Y+margin.H, page.Y+page.H
	}
	b.Frame.X = anchoredPosition(x, x0, x1, b.Frame.W, xOff, fields.page)
	b.Frame.Y = anchoredPosition(y, y0, y1, b.Frame.H, yOff, fields.page)
}

func anchoredPosition(anchor docx.ImageAnchor, start, end, extent, offset float64, page int) float64 {
	switch anchor.Align {
	case "center":
		return (start + end - extent) / 2
	case "right", "bottom":
		return end - extent
	case "inside", "outside":
		if (page%2 != 0) == (anchor.Align == "inside") {
			return start
		}
		return end - extent
	case "left", "top":
		return start
	default:
		return start + offset
	}
}

func (b ImageBox) Bounds() Rect { return b.Frame }

func imageBox(image *docx.Image, path []int, width float64) ImageBox {
	w := max(0, float64(image.WidthEMU)/emuPerPoint)
	h := max(0, float64(image.HeightEMU)/emuPerPoint)
	if w > width && width > 0 {
		h *= width / w
		w = width
	}
	return ImageBox{
		Image: image, Path: path, Wrap: image.Wrap,
		Frame: Rect{W: w, H: h},
	}
}

func floatingArea(width float64, images []ImageBox) lineArea {
	return func(y, height float64) (left, right, top float64) {
		const gap = 4
		for {
			left, right, top = 0, width, y
			for _, image := range images {
				r := image.Frame
				if y >= r.Y+r.H+gap || y+height <= r.Y-gap {
					continue
				}
				switch image.Wrap {
				case "topBottom":
					top = max(top, r.Y+r.H+gap)
				case "square", "tight":
					start, end := r.X, r.X+r.W
					if image.Wrap == "tight" && len(image.Image.Contour) >= 3 {
						start, end = contourSpan(image, y-gap, y+height+gap)
						if start > end {
							continue
						}
					}
					if start-left >= right-end {
						right = min(right, start-gap)
					} else {
						left = max(left, end+gap)
					}
					if right-left < 1 {
						top = max(top, r.Y+r.H+gap)
					}
				}
			}
			if top == y {
				return
			}
			y = top
		}
	}
}

func contourSpan(image ImageBox, top, bottom float64) (left, right float64) {
	left, right = math.Inf(1), math.Inf(-1)
	points, r := image.Image.Contour, image.Frame
	toPoint := func(p docx.ImagePoint) (x, y float64) {
		return r.X + r.W*float64(p.X)/21600, r.Y + r.H*float64(p.Y)/21600
	}
	include := func(x float64) {
		left, right = min(left, x), max(right, x)
	}
	ax, ay := toPoint(points[len(points)-1])
	for _, p := range points {
		bx, by := toPoint(p)
		if by >= top && by <= bottom {
			include(bx)
		}
		for _, y := range []float64{top, bottom} {
			if y > min(ay, by) && y < max(ay, by) {
				include(ax + (bx-ax)*(y-ay)/(by-ay))
			}
		}
		ax, ay = bx, by
	}
	return left, right
}
