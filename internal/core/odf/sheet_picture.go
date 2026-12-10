package odf

import (
	"bytes"
	"fmt"
	"image"
	"math"

	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/core/sheet"
)

func (a *archive) importSheetPicture(book *sheet.Workbook, ws *sheet.Sheet, frame *xmlx.Node, anchor sheet.Ref, inCell bool) error {
	ref := frame.Child(draw, "image").Get(xlink, "href")
	if ref == "" {
		return nil
	}
	data, _, err := a.picture(ref)
	if err != nil {
		return nil
	}
	x := float64(length(frame.Get(svg, "x"))) / 9525
	y := float64(length(frame.Get(svg, "y"))) / 9525
	if !inCell {
		anchor.Col, x = sheetPictureAnchor(x, sheet.MaxCols, func(i int) float64 { return columnPixels(ws, i) })
		anchor.Row, y = sheetPictureAnchor(y, sheet.MaxRows, func(i int) float64 { return rowPixels(ws, i) })
	}
	return book.ImportPicture(ws, anchor, data, x, y,
		float64(length(frame.Get(svg, "width")))/9525, float64(length(frame.Get(svg, "height")))/9525)
}

func sheetPictureAnchor(at float64, count int, extent func(int) float64) (int, float64) {
	at = max(0, at)
	for i := 0; i < count-1; i++ {
		size := extent(i)
		if at < size-.005 {
			return i, max(0, at)
		}
		at -= size
	}
	return count - 1, max(0, at)
}

func columnPixels(ws *sheet.Sheet, column int) float64 {
	return max(1, math.Floor(ws.ColWidth(column)*7+5))
}

func rowPixels(ws *sheet.Sheet, row int) float64 {
	return max(1, math.Round(ws.RowHeight(row)*4/3))
}

func sheetPictureOffset(from, to int, extent func(int) float64) float64 {
	var size float64
	for i := from; i < to; i++ {
		size += extent(i)
	}
	return size
}

func (o *output) writeSheetPictures(book *sheet.Workbook, ws *sheet.Sheet) {
	pictures := book.DrawingObjects(ws.Name())
	wrote := false
	col := func(i int) float64 { return columnPixels(ws, i) }
	row := func(i int) float64 { return rowPixels(ws, i) }
	for _, item := range pictures {
		if len(item.Picture) == 0 {
			continue
		}
		width, height := item.Width, item.Height
		if width <= 0 || height <= 0 {
			width = sheetPictureOffset(item.Anchor.Col, item.End.Col, col) + item.EndX - item.X
			height = sheetPictureOffset(item.Anchor.Row, item.End.Row, row) + item.EndY - item.Y
		}
		if width <= 0 || height <= 0 {
			cfg, _, err := image.DecodeConfig(bytes.NewReader(item.Picture))
			if err != nil {
				continue
			}
			width, height = float64(cfg.Width), float64(cfg.Height)
		}
		if !wrote {
			o.body.WriteString("<table:shapes>")
			wrote = true
		}
		x := sheetPictureOffset(0, item.Anchor.Col, col) + item.X
		y := sheetPictureOffset(0, item.Anchor.Row, row) + item.Y
		name := o.picture(item.Picture, imageExt(item.Picture))
		fmt.Fprintf(&o.body, `<draw:frame svg:x="%s" svg:y="%s" svg:width="%s" svg:height="%s">%s</draw:frame>`,
			emu(int64(x*9525)), emu(int64(y*9525)), emu(int64(width*9525)), emu(int64(height*9525)), imageLink(name))
	}
	if wrote {
		o.body.WriteString("</table:shapes>")
	}
}
