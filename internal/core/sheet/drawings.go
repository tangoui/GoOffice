package sheet

import (
	"bytes"
	"errors"
	"image"
	"net/url"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/ooxml/xmlx"
)

type WorksheetDrawing struct {
	Anchor, End      Ref
	X, Y, EndX, EndY float64
	Width, Height    float64
	Preset, Text     string
	Picture          []byte
	Fill             string
	TextBox          bool
}

type InsertSheetShape struct {
	Sheet         string
	At            Ref
	Preset, Text  string
	TextBox       bool
	Width, Height uint
}

func (op InsertSheetShape) Apply(w *Workbook) (Op, error) {
	if !op.At.Valid() || op.Preset == "" {
		return nil, errors.New("请选择有效的位置和形状")
	}
	shape := excelize.Shape{
		Cell: FormatRef(op.At), Type: op.Preset, Width: 150, Height: 92,
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DEF3E7"}},
		Line: excelize.ShapeLine{Color: "1F9D55"},
	}
	if op.TextBox {
		shape.Width, shape.Height = 216, 74
		shape.Fill.Color = []string{"FFFFFF"}
	}
	if op.Width > 0 && op.Height > 0 {
		shape.Width, shape.Height = op.Width, op.Height
	}
	if op.Text != "" {
		shape.Paragraph = []excelize.RichTextRun{{Text: op.Text, Font: &excelize.Font{Color: "1D2129", Size: 13}}}
	}
	return w.sheetLayout(op.Sheet, func(name string) error { return w.file.AddShape(name, &shape) })
}

type InsertSheetPicture struct {
	Sheet string
	At    Ref
	Data  []byte
}

func (op InsertSheetPicture) Apply(w *Workbook) (Op, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(op.Data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16000 || cfg.Height > 16000 {
		return nil, errors.New("无法读取图片或图片尺寸过大")
	}
	ratio := min(1, 320/float64(cfg.Width), 240/float64(cfg.Height))
	picture := &excelize.Picture{Extension: "." + format, File: op.Data, Format: &excelize.GraphicOptions{
		ScaleX: ratio, ScaleY: ratio, AltText: "图片",
	}}
	return w.sheetLayout(op.Sheet, func(name string) error {
		return w.file.AddPictureFromBytes(name, FormatRef(op.At), picture)
	})
}

type SetSheetLink struct {
	Sheet, Target string
	At            Ref
}

func (op SetSheetLink) Apply(w *Workbook) (Op, error) {
	target := strings.TrimSpace(op.Target)
	linkType := "External"
	if strings.HasPrefix(target, "#") {
		linkType, target = "Location", strings.TrimPrefix(target, "#")
	} else if target == "" {
		linkType = "None"
	} else {
		u, err := url.Parse(target)
		if err != nil || !(u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "mailto") {
			return nil, errors.New("请输入网页、邮件或以 # 开头的工作簿内地址")
		}
	}
	return w.sheetLayout(op.Sheet, func(name string) error {
		at := FormatRef(op.At)
		if err := w.file.SetCellHyperLink(name, at, target, linkType); err != nil {
			return err
		}
		value, err := w.file.GetCellValue(name, at)
		if err == nil && value == "" && target != "" {
			err = w.file.SetCellStr(name, at, op.Target)
		}
		return err
	})
}

func (w *Workbook) SheetLink(name string, at Ref) string {
	_, value, _ := w.file.GetCellHyperLink(name, FormatRef(at))
	return value
}

type SetSheetNote struct {
	Sheet, Text string
	At          Ref
}

func (op SetSheetNote) Apply(w *Workbook) (Op, error) {
	return w.sheetLayout(op.Sheet, func(name string) error {
		at := FormatRef(op.At)
		if w.SheetNote(name, op.At) != "" {
			if err := w.file.DeleteComment(name, at); err != nil {
				return err
			}
		}
		if text := strings.TrimSpace(op.Text); text != "" {
			return w.file.AddComment(name, excelize.Comment{Cell: at, Author: "编辑者", Text: text})
		}
		return nil
	})
}

func (w *Workbook) SheetNote(name string, at Ref) string {
	return w.SheetNotes(name)[at]
}

func (w *Workbook) SheetNotes(name string) map[Ref]string {
	notes, _ := w.file.GetComments(name)
	if len(notes) == 0 {
		return nil
	}
	out := make(map[Ref]string, len(notes))
	for _, note := range notes {
		at, err := ParseRef(note.Cell)
		if err != nil {
			continue
		}
		text := note.Text
		if text == "" {
			var b strings.Builder
			for _, p := range note.Paragraph {
				b.WriteString(p.Text)
			}
			text = b.String()
		}
		out[at] = text
	}
	return out
}

func (w *Workbook) DrawingObjects(sheet string) []WorksheetDrawing {
	ws := w.Sheet(sheet)
	if ws == nil {
		return nil
	}
	var out []WorksheetDrawing
	for _, drawing := range w.relatedDrawingParts(ws.part, "drawing") {
		root, err := xmlx.Parse(w.partBytes(drawing))
		if err != nil {
			continue
		}
		xdr := root.Namespace()
		links := w.relatedDrawingParts(drawing, "image")
		for _, anchor := range root.Children {
			if anchor.Name.Local != "twoCellAnchor" && anchor.Name.Local != "oneCellAnchor" {
				continue
			}
			sp, pic := anchor.Child(xdr, "sp"), anchor.Child(xdr, "pic")
			if sp == nil && pic == nil {
				continue
			}
			pos, x, y := chartMarker(anchor.Child(xdr, "from"), xdr)
			end, ex, ey := chartMarker(anchor.Child(xdr, "to"), xdr)
			ext := anchor.Child(xdr, "ext")
			item := WorksheetDrawing{Anchor: pos, End: end, X: x, Y: y, EndX: ex, EndY: ey,
				Width: float64(ext.Int64("", "cx")) / 9525, Height: float64(ext.Int64("", "cy")) / 9525}
			if sp != nil {
				metadata := sp.Child(xdr, "spPr")
				item.Preset = metadata.Child(drawingNamespace, "prstGeom").Get("", "prst")
				item.Fill = metadata.Child(drawingNamespace, "solidFill").Child(drawingNamespace, "srgbClr").Get("", "val")
				item.TextBox = sp.Child(xdr, "nvSpPr").Child(xdr, "cNvSpPr").Get("", "txBox") == "1"
				item.Text = shapeText(sp.Child(xdr, "txBody"))
			} else {
				id := pic.Child(xdr, "blipFill").Child(drawingNamespace, "blip").Get(officeRelationships, "embed")
				item.Picture = w.partBytes(links[id])
			}
			out = append(out, item)
		}
	}
	return out
}

func shapeText(body *xmlx.Node) string {
	var paragraphs []string
	for _, para := range body.Elements(drawingNamespace, "p") {
		var text strings.Builder
		for _, run := range para.Elements(drawingNamespace, "r") {
			text.WriteString(run.Child(drawingNamespace, "t").Content())
		}
		paragraphs = append(paragraphs, text.String())
	}
	return strings.Join(paragraphs, "\n")
}
