package docview

import (
	"slices"

	"onepage-office/internal/core/ooxml/docx"
)

type Bookmark struct {
	ID, Name string
	Position Pos
}

func (e *Editor) Bookmarks() []Bookmark {
	var bookmarks []Bookmark
	for _, ref := range e.paragraphs {
		at := ref.pos
		for _, inline := range ref.p.Inlines {
			id, name, open, ok := e.Document.BookmarkMarker(inline)
			if ok && open && name != "" && name[0] != '_' {
				bookmarks = append(bookmarks, Bookmark{ID: id, Name: name, Position: at})
			}
			at.Offset += inlineSize(inline)
		}
	}
	return bookmarks
}

func (e *Editor) AddBookmark(name string) error {
	start, end, err := e.Document.NewBookmark(name)
	if err != nil {
		return err
	}
	a, b := e.Selection.Ordered()
	first, last := e.Paragraph(a), e.Paragraph(b)
	if first == nil || last == nil {
		return nil
	}
	if first == last {
		head, rest := splitInlines(first.Inlines, a.Offset)
		selected, tail := splitInlines(rest, b.Offset-a.Offset)
		inlines := append(append(head, start), selected...)
		inlines = append(append(inlines, end), tail...)
		e.apply([]action{e.setParagraph(a, first, first.Props, inlines)}, e.Selection, timeZero)
	} else {
		head, tail := splitInlines(first.Inlines, a.Offset)
		lastHead, lastTail := splitInlines(last.Inlines, b.Offset)
		e.apply([]action{
			e.setParagraph(a, first, first.Props, append(append(head, start), tail...)),
			e.setParagraph(b, last, last.Props, append(append(lastHead, end), lastTail...)),
		}, e.Selection, timeZero)
	}
	return nil
}

func (e *Editor) DeleteBookmark(id string) {
	var edits []action
	for _, ref := range e.paragraphs {
		inlines := slices.DeleteFunc(slices.Clone(ref.p.Inlines), func(inline docx.Inline) bool {
			found, _, _, ok := e.Document.BookmarkMarker(inline)
			return ok && found == id
		})
		if len(inlines) != len(ref.p.Inlines) {
			edits = append(edits, e.setParagraph(ref.pos, ref.p, ref.p.Props, inlines))
		}
	}
	e.apply(edits, e.Selection, timeZero)
}
