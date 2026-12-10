package legacyppt

import (
	"fmt"
	"strings"

	"onepage-office/internal/core/officeart"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

type legacyShape struct {
	x           dml.Xfrm
	geom        string
	name        string
	fill, line  dml.Paint
	text        legacyText
	placeholder byte
	picture     uint32
	outline     int
}

func (m *importer) walk(data []byte, visit func(officeart.Record), depth int) {
	if depth > 32 {
		m.partial = true
		return
	}
	for len(data) != 0 && m.ctx.Err() == nil {
		r, rest, err := officeart.Next(data)
		if err != nil {
			m.partial = true
			return
		}
		visit(r)
		if r.Version == 15 {
			m.walk(r.Data, visit, depth+1)
		}
		data = rest
	}
}

func (m *importer) readPictures(data []byte) {
	m.walk(data, func(r officeart.Record) {
		if r.Type != 0xf007 || len(r.Data) < 36 {
			return
		}
		pic := officeart.Picture{}
		offset, at := u32(r.Data[28:]), 36+int(r.Data[33])
		if at < len(r.Data) {
			pic = officeart.EmbeddedPicture(r.Data[at:])
		}
		if pic.Data == nil {
			if blip, ok := recordAt(m.pictures, offset); ok {
				pic = blip.Blip()
			}
		}
		m.images = append(m.images, pic)
	}, 0)
}

func (m *importer) shapes(data []byte, outline []legacyText) []legacyShape {
	var out []legacyShape
	m.walk(data, func(r officeart.Record) {
		if r.Type == 0xf004 {
			shape, ok := m.readShape(r.Data, outline)
			if ok {
				out = append(out, shape)
			}
		}
	}, 0)
	return out
}

func (m *importer) readShape(raw []byte, outline []legacyText) (legacyShape, bool) {
	out := legacyShape{geom: "rect", outline: -1}
	var flags uint32
	for len(raw) != 0 {
		r, rest, err := officeart.Next(raw)
		if err != nil {
			m.partial = true
			break
		}
		raw = rest
		switch r.Type {
		case 0xf00a:
			if len(r.Data) >= 8 {
				flags = u32(r.Data[4:])
				out.geom = geometry(r.Instance)
				out.x.FlipH, out.x.FlipV = flags&0x40 != 0, flags&0x80 != 0
			}
		case 0xf00b:
			out.options(r)
		case 0xf00f, 0xf010:
			out.anchor(r.Data, r.Type == 0xf00f)
		case 0xf00d:
			var texts []legacyText
			for box := r.Data; len(box) != 0; {
				text, rest, err := officeart.Next(box)
				if err != nil {
					m.partial = true
					break
				}
				if text.Type == outlineText && len(text.Data) >= 4 {
					index := u32(text.Data)
					if uint64(index) < uint64(len(outline)) {
						out.outline = int(index)
						out.text = outline[index]
					}
				} else {
					parseTextRecord(&texts, text)
				}
				box = rest
			}
			if len(texts) != 0 {
				out.text = texts[0]
			}
		case 0xf011:
			if data := firstChild(r.Data, placeholder).Data; len(data) >= 6 {
				out.placeholder = data[4]
			}
		}
	}
	return out, flags&0x0009 == 0
}

func (s *legacyShape) anchor(b []byte, child bool) {
	var l, t, r, bottom int32
	if len(b) == 8 && !child {
		t, l, r, bottom = int32(int16(u16(b))), int32(int16(u16(b[2:]))), int32(int16(u16(b[4:]))), int32(int16(u16(b[6:])))
	} else if len(b) >= 16 {
		l, t, r, bottom = int32(u32(b)), int32(u32(b[4:])), int32(u32(b[8:])), int32(u32(b[12:]))
		if !child {
			t, l = l, t
		}
	} else {
		return
	}
	s.x.OffX, s.x.OffY = emu(l), emu(t)
	s.x.ExtCX, s.x.ExtCY = emu(r)-emu(l), emu(bottom)-emu(t)
}

func (s *legacyShape) options(r officeart.Record) {
	count := min(int(r.Instance), len(r.Data)/6)
	complex := r.Data[count*6:]
	for i := range count {
		attr, value := u16(r.Data[i*6:]), u32(r.Data[i*6+2:])
		id := attr & 0x3fff
		if attr&0x8000 != 0 {
			if uint64(value) > uint64(len(complex)) {
				return
			}
			if id == 0x0380 {
				s.name = strings.TrimRight(utf16String(complex[:value]), "\x00")
			}
			complex = complex[value:]
			continue
		}
		switch id {
		case 4:
			s.x.RotDeg60k = int(int64(int32(value)) * 60000 / 65536)
		case 0x0104:
			s.picture = value
		case 0x0181:
			s.fill = officePaint(value)
		case 0x01bf:
			if value&0x00100000 != 0 && value&0x10 == 0 {
				s.fill = dml.Paint{Kind: "noFill"}
			}
		case 0x01c0:
			s.line = officePaint(value)
		case 0x01cb:
			s.line.WidthEMU = int64(value)
		case 0x01ff:
			if value&0x00080000 != 0 && value&8 == 0 {
				s.line = dml.Paint{Kind: "noFill"}
			}
		}
	}
}

func officePaint(value uint32) dml.Paint {
	if value>>24 == 0 {
		return dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: fmt.Sprintf("%02X%02X%02X", byte(value), byte(value>>8), byte(value>>16))}}
	}
	if value&0x08000000 != 0 && byte(value) < 8 {
		key := [...]string{"lt1", "tx1", "dk1", "tx1", "lt1", "accent1", "hlink", "folHlink"}[byte(value)]
		return dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "schemeClr", Value: key}}
	}
	return dml.Paint{}
}

func (s legacyShape) shape(id int) *pptx.SpShape {
	if s.name == "" {
		s.name = fmt.Sprintf("形状 %d", id)
	}
	sp := &pptx.SpShape{ID: id, Name: s.name, Xfrm: s.x, Geom: s.geom, Fill: s.fill, Line: s.line}
	if text := strings.TrimRight(s.text.value, "\x00\r"); text != "" {
		sp.Text = &dml.TextBody{Fit: "normAutofit"}
		size := 2000
		if s.text.kind == 0 || s.text.kind == 6 {
			size = 3200
		}
		for _, line := range strings.Split(text, "\r") {
			var para dml.Para
			for i, run := range strings.Split(line, "\v") {
				if i != 0 {
					para.Runs = append(para.Runs, dml.Run{Kind: "br"})
				}
				para.Runs = append(para.Runs, dml.Run{Text: run, SizeHundredthPt: size})
			}
			sp.Text.Paras = append(sp.Text.Paras, para)
		}
	}
	return sp
}

func (m *importer) addShape(slide *pptx.Slide, shape legacyShape) {
	if shape.x.ExtCX <= 0 || shape.x.ExtCY <= 0 {
		if shape.text.value == "" {
			return
		}
		shape.x = m.fallback(len(slide.Shapes))
	}
	if shape.picture != 0 {
		if uint64(shape.picture) <= uint64(len(m.images)) {
			pic := m.images[shape.picture-1]
			if pic.Data != nil {
				_, err := slide.AddPicture(pic.Data, shape.name, shape.x)
				if err == nil {
					return
				}
			}
		}
		m.partial = true
		return
	}
	slide.AddShape(shape.shape(len(slide.Shapes) + 2))
}

func inheritPlaceholder(child, master byte) bool {
	switch child {
	case 13, 15, 17:
		return master == 1 || master == 3
	case 14, 16, 18, 19, 20, 21, 22, 23, 24, 25, 26:
		return master == 2 || master == 4
	}
	return child == master
}

func geometry(id uint16) string {
	switch id {
	case 1, 75, 202:
		return "rect"
	case 2:
		return "roundRect"
	case 3:
		return "ellipse"
	case 4:
		return "diamond"
	case 5:
		return "triangle"
	case 6:
		return "rtTriangle"
	case 7:
		return "parallelogram"
	case 8:
		return "trapezoid"
	case 9:
		return "hexagon"
	case 10:
		return "octagon"
	case 11:
		return "plus"
	case 12:
		return "star5"
	case 13:
		return "rightArrow"
	case 15:
		return "homePlate"
	case 16:
		return "cube"
	case 17:
		return "balloon"
	case 18:
		return "star16"
	case 19:
		return "arc"
	case 20, 32:
		return "line"
	case 21:
		return "plaque"
	case 22:
		return "can"
	case 23:
		return "donut"
	case 33, 34, 35, 36:
		return "bentConnector3"
	case 37, 38, 39, 40:
		return "curvedConnector3"
	case 55:
		return "chevron"
	case 56:
		return "pentagon"
	case 57:
		return "noSmoking"
	case 58:
		return "star8"
	case 59:
		return "star16"
	case 60:
		return "star32"
	case 61:
		return "wedgeRectCallout"
	case 62:
		return "wedgeRoundRectCallout"
	case 63:
		return "wedgeEllipseCallout"
	case 64:
		return "wave"
	case 65:
		return "foldedCorner"
	case 66:
		return "leftArrow"
	case 67:
		return "downArrow"
	case 68:
		return "upArrow"
	case 69:
		return "leftRightArrow"
	case 70:
		return "upDownArrow"
	case 71:
		return "irregularSeal1"
	case 72:
		return "irregularSeal2"
	case 73:
		return "lightningBolt"
	case 74:
		return "heart"
	default:
		return "rect"
	}
}
