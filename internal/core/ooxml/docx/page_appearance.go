package docx

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) SetPageBackground(color string) {
	d.PageBackground = color
	d.main.dirty = true
}

func (d *Document) writePageBackground(root *xmlx.Node) {
	old := root.Child(d.words.word, "background")
	if old.Get(d.words.word, "color") == d.PageBackground {
		return
	}
	if d.PageBackground == "" {
		root.Children = slices.DeleteFunc(slices.Clone(root.Children), func(n xmlx.Node) bool {
			return n.Is(d.words.word, "background")
		})
		return
	}
	background := originalOr(old, d.node(root, "background"))
	d.attr(&background, "color", d.PageBackground)
	if old == nil {
		root.Children = slices.Insert(slices.Clone(root.Children), 0, background)
	} else {
		replaceChild(root, old, background)
	}
}

func (d *Document) writePageBorder(section *xmlx.Node, value Border) {
	section.Children = slices.DeleteFunc(slices.Clone(section.Children), func(n xmlx.Node) bool {
		return n.Is(d.words.word, "pgBorders")
	})
	if value.Style == "" || value.Style == "none" {
		return
	}
	borders := d.node(section, "pgBorders")
	d.attr(&borders, "offsetFrom", "page")
	for _, edge := range []string{"top", "left", "bottom", "right"} {
		n := d.node(&borders, edge)
		d.attr(&n, "val", value.Style)
		d.attr(&n, "color", value.Color)
		d.attr(&n, "sz", strconv.Itoa(value.SizeEighthPt))
		d.attr(&n, "space", strconv.Itoa(value.SpacePt))
		borders.Children = append(borders.Children, n)
	}
	at := len(section.Children)
	for i := range section.Children {
		switch section.Children[i].Name.Local {
		case "lnNumType", "pgNumType", "cols", "formProt", "vAlign", "noEndnote", "titlePg", "textDirection", "bidi", "rtlGutter", "docGrid":
			at = min(at, i)
		}
	}
	section.Children = slices.Insert(section.Children, at, borders)
}
