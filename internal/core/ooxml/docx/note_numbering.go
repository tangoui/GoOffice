package docx

import (
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) NoteNumbering(endnote bool) NoteNumbering {
	if endnote {
		return d.Settings.EndnoteNumbering
	}
	return d.Settings.FootnoteNumbering
}

func (d *Document) SetNoteNumbering(endnote bool, number NoteNumbering) {
	if endnote {
		d.Settings.EndnoteNumbering = number
	} else {
		d.Settings.FootnoteNumbering = number
	}
	if d.settingsPart == nil {
		d.settingsPart = d.addRelatedPart("settings", "settings", "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml")
		d.initSettingsWriter(d.settingsPart)
	}
	d.settingsPart.dirty = true
}

func (d *Document) readNoteNumbering(root *xmlx.Node, tag string) NoteNumbering {
	ns := d.words.word
	n := root.Child(ns, tag)
	return NoteNumbering{Format: n.Child(ns, "numFmt").Get(ns, "val"), Start: n.Child(ns, "numStart").Int(ns, "val")}
}

func (d *Document) writeNoteNumbering(root *xmlx.Node, tag string, number NoteNumbering) {
	if d.readNoteNumbering(root, tag) == number {
		return
	}
	ns := d.words.word
	old := root.Child(ns, tag)
	n := originalOr(old, d.node(root, tag))
	n.Children = slices.DeleteFunc(slices.Clone(n.Children), func(child xmlx.Node) bool {
		return child.Is(ns, "numFmt") || child.Is(ns, "numStart")
	})
	var props []xmlx.Node
	if number.Format != "" {
		props = append(props, d.val(&n, "numFmt", number.Format))
	}
	if number.Start > 0 {
		props = append(props, d.val(&n, "numStart", strconv.Itoa(number.Start)))
	}
	at := 0
	if len(n.Children) != 0 && n.Children[0].Is(ns, "pos") {
		at = 1
	}
	n.Children = slices.Insert(n.Children, at, props...)
	replaceChild(root, old, n)
}
