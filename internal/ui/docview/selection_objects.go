package docview

import "onepage-office/internal/core/ooxml/docx"

type OutlineObject struct {
	Kind  string
	Name  string
	Range Selection
}

func (e *Editor) SelectableObjects() []OutlineObject {
	var result []OutlineObject
	for _, ref := range e.paragraphs {
		offset := 0
		for _, item := range ref.p.Inlines {
			size := inlineSize(item)
			object := OutlineObject{Range: Selection{Pos{ref.pos.Path, offset}, Pos{ref.pos.Path, offset + size}}}
			switch value := item.(type) {
			case *docx.Image:
				object.Kind = "ribbon.toolbar.pictures"
			case *docx.TextBox:
				object.Kind = "ribbon.toolbar.textBox"
			case *docx.WordArt:
				object.Kind, object.Name = "doc.parity.wordArt", value.Text
			case *docx.Attachment:
				object.Kind, object.Name = "doc.parity.attachment", value.Name
			}
			if object.Kind != "" {
				result = append(result, object)
			}
			offset += size
		}
	}
	return result
}

func (e *Editor) SelectContainingTable() bool {
	table, _, _ := e.TableAtCaret()
	if table == nil {
		return false
	}
	at := e.Selection.Focus.Path[0]
	start := e.positionIndex(Pos{Path: []int{at}})
	end := e.positionIndex(Pos{Path: []int{at + 1}}) - 1
	if start < 0 || end < start || end >= len(e.paragraphs) {
		return false
	}
	a, b := e.paragraphs[start], e.paragraphs[end]
	e.SetCaret(a.pos, false)
	e.SetCaret(Pos{b.pos.Path, len(visible(b.p))}, true)
	return true
}
