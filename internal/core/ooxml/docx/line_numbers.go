package docx

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) readLineNumbering(n *xmlx.Node) LineNumbering {
	ns := d.words.word
	return LineNumbering{
		CountBy: n.Int(ns, "countBy"), Start: n.Int(ns, "start"),
		DistanceTwips: n.Int(ns, "distance"), Restart: n.Get(ns, "restart"),
	}
}

func (d *Document) writeLineNumbering(section *xmlx.Node, value LineNumbering) {
	ns := d.words.word
	old := section.Child(ns, "lnNumType")
	if value == d.readLineNumbering(old) {
		return
	}
	if value.CountBy == 0 {
		section.Children = slices.DeleteFunc(slices.Clone(section.Children), func(n xmlx.Node) bool {
			return n.Is(ns, "lnNumType")
		})
		return
	}
	item := originalOr(old, d.node(section, "lnNumType"))
	d.attr(&item, "countBy", strconv.Itoa(value.CountBy))
	d.attr(&item, "start", strconv.Itoa(value.Start))
	d.attr(&item, "distance", strconv.Itoa(value.DistanceTwips))
	if value.Restart != "" {
		d.attr(&item, "restart", value.Restart)
	}
	if old != nil {
		replaceChild(section, old, item)
		return
	}
	at := slices.IndexFunc(section.Children, func(n xmlx.Node) bool {
		return n.Namespace() == ns && slices.Contains([]string{"pgNumType", "cols", "formProt", "vAlign", "noEndnote", "titlePg", "textDirection", "bidi", "rtlGutter", "docGrid", "sectPrChange"}, n.Name.Local)
	})
	if at < 0 {
		at = len(section.Children)
	}
	section.Children = slices.Insert(slices.Clone(section.Children), at, item)
}
