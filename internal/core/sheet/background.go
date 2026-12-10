package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"slices"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/xmlx"
)

const maxSheetBackground = 32 << 20

type SetSheetBackground struct {
	Sheet     string
	Data      []byte
	Watermark bool
}

func (s *Sheet) Background() image.Image { return s.background }

func (w *Workbook) SheetHasWatermark(name string) bool {
	ws := w.Sheet(name)
	if ws == nil || ws.background == nil {
		return false
	}
	for _, property := range w.fileCustomProps() {
		if property.Name == watermarkKey(ws) {
			value, _ := property.Value.(bool)
			return value
		}
	}
	return false
}

func (w *Workbook) fileCustomProps() []excelize.CustomProperty {
	props, _ := w.file.GetCustomProps()
	return props
}

func watermarkKey(ws *Sheet) string { return "OnePageWatermark." + ws.part }

func (op SetSheetBackground) Apply(w *Workbook) (Op, error) {
	ws, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if len(op.Data) == 0 {
		if ws.background == nil || op.Watermark && !w.SheetHasWatermark(ws.name) {
			return nil, nil
		}
		return w.editWorksheetXML(ws, Range{}, func(root *xmlx.Node) error {
			ns := root.Namespace()
			root.Children = slices.DeleteFunc(root.Children, func(node xmlx.Node) bool { return node.Is(ns, "picture") })
			return w.file.SetCustomProps(excelize.CustomProperty{Name: watermarkKey(ws)})
		})
	}
	_, format, valid := sheetBackgroundConfig(op.Data)
	if !valid {
		return nil, i18n.Error("sheet.dropdown.invalidBackground")
	}
	return w.reshape(Change{Sheet: ws.name, Structural: true}, [2]string{}, func() error {
		if err := w.file.SetSheetBackgroundFromBytes(ws.name, "."+format, op.Data); err != nil {
			return err
		}
		return w.file.SetCustomProps(excelize.CustomProperty{Name: watermarkKey(ws), Value: op.Watermark})
	})
}

func sheetBackgroundConfig(data []byte) (image.Config, string, bool) {
	if len(data) == 0 || len(data) > maxSheetBackground {
		return image.Config{}, "", false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	return cfg, format, err == nil && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width)*int64(cfg.Height) <= 24_000_000
}

func (s *Sheet) readSheetBackground(ctx context.Context, z *zip.Reader, id string) {
	if id == "" {
		return
	}
	var relations struct {
		Rels []relationship `xml:"Relationship"`
	}
	relPart := path.Join(path.Dir(s.part), "_rels", path.Base(s.part)+".rels")
	if decodePart(ctx, z, relPart, &relations) != nil {
		return
	}
	for _, rel := range relations.Rels {
		if rel.ID != id || rel.Mode == "External" || rel.kind() != "image" {
			continue
		}
		handle, err := z.Open(rel.part(s.part))
		if err != nil {
			return
		}
		defer handle.Close()
		data, err := io.ReadAll(io.LimitReader(contextReader{ctx, handle}, maxSheetBackground+1))
		if err == nil {
			if _, _, valid := sheetBackgroundConfig(data); valid {
				s.background, _, _ = image.Decode(bytes.NewReader(data))
			}
		}
		return
	}
}
