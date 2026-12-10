package sheet

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/xuri/excelize/v2"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"

	"onepage-office/internal/core/officeart"
)

func biffBlips(parts [][]byte) []officeart.Picture {
	var pictures []officeart.Picture
	biffDrawRecords(bytes.Join(parts, nil), 0, func(r officeart.Record) {
		if r.Type == 0xf007 && len(r.Data) >= 36 {
			pictures = append(pictures, officeart.EmbeddedPicture(r.Data[36+min(int(r.Data[33]), len(r.Data)-36):]))
		}
	})
	return pictures
}

func biffDrawRecords(data []byte, depth int, visit func(officeart.Record)) {
	if depth > 32 {
		return
	}
	for len(data) != 0 {
		record, rest, err := officeart.Next(data)
		if err != nil {
			return
		}
		visit(record)
		if record.Version == 15 {
			biffDrawRecords(record.Data, depth+1, visit)
		}
		data = rest
	}
}

func (w *biffWorksheet) importPictures() {
	m := w.importer
	biffDrawRecords(w.drawing.Bytes(), 0, func(container officeart.Record) {
		if container.Type != 0xf004 {
			return
		}
		var anchor []byte
		var blip uint32
		for data := container.Data; len(data) > 0; {
			r, rest, err := officeart.Next(data)
			if err != nil {
				break
			}
			data = rest
			switch r.Type {
			case 0xf00b:
				for i := 0; i < min(int(r.Instance), len(r.Data)/6); i++ {
					if bu16(r.Data[i*6:])&0x3fff == 0x0104 {
						blip = bu32(r.Data[i*6+2:])
					}
				}
			case 0xf010:
				anchor = r.Data
			}
		}
		if blip == 0 {
			return
		}
		if uint64(blip) > uint64(len(m.blips)) || len(anchor) < 18 {
			m.partial = true
			return
		}
		picture := m.blips[blip-1]
		cfg, _, err := image.DecodeConfig(bytes.NewReader(picture.Data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16000 || cfg.Height > 16000 {
			m.partial = true
			return
		}
		at := Ref{Col: int(bu16(anchor[2:])), Row: int(bu16(anchor[6:]))}
		end := Ref{Col: int(bu16(anchor[10:])), Row: int(bu16(anchor[14:]))}
		if at.Col > 255 || end.Col > 255 || at.Col > end.Col || at.Row > end.Row {
			m.partial = true
			return
		}
		colPixels := func(c int) float64 { return w.sheet.ColWidth(c)*7 + 5 }
		rowPixels := func(r int) float64 { return w.sheet.RowHeight(r) * 4 / 3 }
		x := colPixels(at.Col) * float64(bu16(anchor[4:])) / 1024
		y := rowPixels(at.Row) * float64(bu16(anchor[8:])) / 256
		width, height := -x, -y
		for c := at.Col; c < end.Col; c++ {
			width += colPixels(c)
		}
		for r := at.Row; r < end.Row; r++ {
			height += rowPixels(r)
		}
		width += colPixels(end.Col) * float64(bu16(anchor[12:])) / 1024
		height += rowPixels(end.Row) * float64(bu16(anchor[16:])) / 256
		options := &excelize.GraphicOptions{OffsetX: int(x), OffsetY: int(y),
			ScaleX: max(width, 1) / float64(cfg.Width), ScaleY: max(height, 1) / float64(cfg.Height)}
		if err := m.book.file.AddPictureFromBytes(w.sheet.name, FormatRef(at), &excelize.Picture{
			Extension: "." + picture.Ext, File: picture.Data, Format: options,
		}); err != nil {
			m.partial = true
		} else {
			m.picturesAdded = true
		}
	})
}
