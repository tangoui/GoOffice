package docx

import (
	"maps"
	"slices"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

// SetNote assigns the body of a footnote or an endnote. Passing nil removes it.
func (d *Document) SetNote(id int, endnote bool, body []Block) {
	kind, prefix, notes := "footnotes", "footnote", d.Footnotes
	if endnote {
		kind, prefix, notes = "endnotes", "endnote", d.Endnotes
	}
	if body == nil {
		delete(notes, id)
	} else {
		notes[id] = body
	}
	part := d.relatedDefinition(kind, kind)
	bindBlocks(part, body)
	part.dirty = true
	part.render = func() xmlx.Node {
		root := *part.root
		processed := map[int]bool{}
		var children []xmlx.Node
		for _, n := range root.Children {
			if !n.Is(d.words.word, prefix) {
				children = append(children, n)
				continue
			}
			noteID := n.Int(d.words.word, "id")
			processed[noteID] = true
			if b, ok := notes[noteID]; ok {
				children = append(children, d.writeBlocks(&n, b))
			}
		}
		for _, noteID := range slices.Sorted(maps.Keys(notes)) {
			if processed[noteID] {
				continue
			}
			n := d.node(&root, prefix)
			d.attr(&n, "id", strconv.Itoa(noteID))
			children = append(children, d.writeBlocks(&n, notes[noteID]))
		}
		root.Children = children
		return root
	}
}
