package ofd

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/core/pdf/engine"
)

type object struct {
	imageUnit    bool
	transform    matrix
	bounds       box
	fill, stroke color.NRGBA
	lineWidth    float64
	path         []pathCommand
	text         *textObject
	image        string
	imageData    []byte
	alpha        uint8
}

type fontResource struct{ name, family, file string }
type textObject struct {
	font        fontResource
	size, scale float64
	codes       []textCode
}
type textCode struct {
	x, y   float64
	dx, dy []float64
	text   string
	glyphs map[int]uint16
}

func (p *parser) pageContent(n *xmlx.Node) []object {
	var out []object
	content := n.Child(Namespace, "Content")
	if content != nil {
		p.readObjects(content, identity, "", 0, &out)
	}
	return out
}

func (p *parser) readObjects(root *xmlx.Node, transform matrix, drawParam string, depth int, out *[]object) {
	if depth > 64 {
		p.left = 0
		return
	}
	for i := range root.Children {
		if p.left <= 0 {
			return
		}
		n := &root.Children[i]
		if n.Kind != xmlx.Element || n.Namespace() != Namespace {
			continue
		}
		p.left--
		b := parseBox(n.Get("", "Boundary"))
		local := transform.mul(translation(b.x, b.y)).mul(parseMatrix(n.Get("", "CTM")))
		param := drawParam
		if v := n.Get("", "DrawParam"); v != "" {
			param = v
		}
		item := object{transform: local, bounds: box{w: b.w, h: b.h}, fill: color.NRGBA{A: 255},
			stroke: color.NRGBA{A: 255}, lineWidth: .353, alpha: 255}
		if a := n.Get("", "Alpha"); a != "" {
			item.alpha = byteValue(a, 255)
		}
		switch n.Name.Local {
		case "Layer", "PageBlock", "CompositeGraphicUnit":
			p.readObjects(n, local, param, depth+1, out)
			continue
		case "PathObject":
			p.applyParam(&item, param, 0)
			p.applyPaint(&item, n)
			if n.Get("", "Fill") != "true" && n.Get("", "Fill") != "1" {
				item.fill.A = 0
			}
			if n.Get("", "Stroke") == "false" || n.Get("", "Stroke") == "0" {
				item.stroke.A = 0
			}
			item.path = readPath(elementText(n, "AbbreviatedData"))
			if len(item.path) == 0 {
				continue
			}
		case "TextObject":
			p.applyParam(&item, param, 0)
			p.applyPaint(&item, n)
			item.text = p.readText(n)
			if item.text == nil {
				continue
			}
			if n.Get("", "Fill") == "false" || n.Get("", "Fill") == "0" {
				item.fill.A = 0
			}
		case "ImageObject":
			item.imageUnit = n.Get("", "CTM") != ""
			item.image = p.image(n.Get("", "ResourceID"))
			if item.image == "" || !b.valid() {
				continue
			}
		default:
			continue
		}
		*out = append(*out, item)
	}
}

func (p *parser) applyParam(o *object, id string, depth int) {
	n := p.drawParam(id)
	if depth > 12 || n == nil {
		return
	}
	if parent := n.Get("", "Relative"); parent != id {
		p.applyParam(o, parent, depth+1)
	}
	p.applyPaint(o, n)
}

func (p *parser) applyPaint(o *object, n *xmlx.Node) {
	if a := n.Child(Namespace, "FillColor"); a != nil {
		o.fill = readColor(a, o.fill)
	}
	if a := n.Child(Namespace, "StrokeColor"); a != nil {
		o.stroke = readColor(a, o.stroke)
	}
	if v := n.Get("", "LineWidth"); v != "" {
		o.lineWidth = max(0, parseNum(v))
	}
}

func byteValue(v string, fallback uint8) uint8 {
	i, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return uint8(min(max(i, 0), 255))
}

func readColor(n *xmlx.Node, fallback color.NRGBA) color.NRGBA {
	f := strings.Fields(n.Get("", "Value"))
	switch len(f) {
	case 1:
		gray := byteValue(f[0], 0)
		fallback.R, fallback.G, fallback.B = gray, gray, gray
	case 3:
		fallback.R, fallback.G, fallback.B = byteValue(f[0], 0), byteValue(f[1], 0), byteValue(f[2], 0)
	case 4:
		c := color.CMYK{C: byteValue(f[0], 0), M: byteValue(f[1], 0), Y: byteValue(f[2], 0), K: byteValue(f[3], 0)}
		fallback.R, fallback.G, fallback.B = color.CMYKToRGB(c.C, c.M, c.Y, c.K)
	}
	fallback.A = byteValue(n.Get("", "Alpha"), fallback.A)
	return fallback
}

func (p *parser) readText(n *xmlx.Node) *textObject {
	size := parseNum(n.Get("", "Size"))
	if size <= 0 || size > 500 {
		return nil
	}
	out := &textObject{font: p.font(n.Get("", "Font")), size: size, scale: 1}
	if s := parseNum(n.Get("", "HScale")); s > 0 && s <= 100 {
		out.scale = s
	}
	x, y := 0.0, 0.0
	for _, c := range n.Elements(Namespace, "TextCode") {
		if v := c.Get("", "X"); v != "" {
			x = parseNum(v)
		}
		if v := c.Get("", "Y"); v != "" {
			y = parseNum(v)
		}
		out.codes = append(out.codes, textCode{x: x, y: y, dx: deltas(c.Get("", "DeltaX")), dy: deltas(c.Get("", "DeltaY")), text: c.Content()})
	}
	var transforms = n.Elements(Namespace, "CGTransform")
	if len(out.codes) == 1 && len(transforms) > 0 {
		// An OFD CGTransform can identify embedded glyph IDs independently
		// of the font's Unicode character map.
		m := make(map[int]uint16)
		for _, tr := range transforms {
			start := tr.Int("", "CodePosition")
			for i, glyph := range strings.Fields(elementText(tr, "Glyphs")) {
				value, err := strconv.ParseUint(glyph, 10, 16)
				if err == nil && start >= 0 && start < 1_000_000 {
					m[start+i] = uint16(value)
				}
			}
		}
		out.codes[0].glyphs = m
	}
	return out
}

func deltas(s string) []float64 {
	var out []float64
	f := strings.Fields(s)
	for i := 0; i < len(f) && len(out) < 100_000; i++ {
		if f[i] == "g" && i+2 < len(f) {
			count, _ := strconv.Atoi(f[i+1])
			for range min(count, 100_000-len(out)) {
				out = append(out, parseNum(f[i+2]))
			}
			i += 2
		} else {
			out = append(out, parseNum(f[i]))
		}
	}
	return out
}

func (p *parser) readAnnotations(filename string, ids map[string]int) error {
	n, err := p.xml(filename)
	if err != nil {
		return err
	}
	for _, item := range n.Elements(Namespace, "Page") {
		index, ok := ids[item.Get("", "PageID")]
		if !ok {
			continue
		}
		f := location(filename, elementText(item, "FileLoc"))
		root, err := p.xml(f)
		if err != nil {
			return err
		}
		if !root.Is(Namespace, "PageAnnot") {
			return fmt.Errorf("%s 不是 OFD 页面注释", f)
		}
		page := &p.doc.pages[index]
		for _, annot := range root.Elements(Namespace, "Annot") {
			appearance := annot.Child(Namespace, "Appearance")
			b := parseBox(appearance.Get("", "Boundary"))
			if appearance != nil && annot.Get("", "Visible") != "false" {
				p.readObjects(appearance, translation(b.x, b.y), "", 0, &page.annotations)
			}
			var note string
			if v := annot.Child(Namespace, "Remark"); v != nil {
				note = strings.TrimSpace(v.Content())
			}
			page.notes = append(page.notes, engine.Annot{
				ID: annot.Get("", "ID"), Type: annotationType(annot.Get("", "Type")),
				Author: annot.Get("", "Creator"), Contents: note,
				Rect: rectMM(b.x-page.box.x, b.y-page.box.y, b.w, b.h),
			})
		}
	}
	return nil
}

func annotationType(s string) string {
	switch s {
	case "Stamp":
		return "stamp"
	case "Path":
		return "ink"
	case "Link":
		return "link"
	}
	return "note"
}

func rectMM(x, y, w, h float64) engine.Rect {
	return engine.Rect{Min: engine.Point{X: x * pointsPerMM, Y: y * pointsPerMM}, Max: engine.Point{X: (x + w) * pointsPerMM, Y: (y + h) * pointsPerMM}}
}
