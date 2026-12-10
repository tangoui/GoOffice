package docx

import (
	"strconv"
	"strings"
	"unicode"

	"onepage-office/internal/core/i18n"
)

func (d *Document) BookmarkMarker(inline Inline) (id, name string, opening, ok bool) {
	raw, ok := inline.(*RawInline)
	if !ok {
		return "", "", false, false
	}
	ns := d.words.word
	if raw.Node.Is(ns, "bookmarkStart") {
		return raw.Node.Get(ns, "id"), raw.Node.Get(ns, "name"), true, true
	}
	if raw.Node.Is(ns, "bookmarkEnd") {
		return raw.Node.Get(ns, "id"), "", false, true
	}
	return "", "", false, false
}

func (d *Document) NewBookmark(name string) (start, end *RawInline, err error) {
	chars := []rune(name)
	if len(chars) == 0 || len(chars) > 40 || !unicode.IsLetter(chars[0]) {
		return nil, nil, i18n.Error("doc.parity.bookmarkInvalid")
	}
	for _, char := range chars[1:] {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) && char != '_' {
			return nil, nil, i18n.Error("doc.parity.bookmarkInvalid")
		}
	}
	nextID, duplicate := 1, false
	d.walkParagraphs(func(p *Paragraph) {
		var visit func([]Inline)
		visit = func(items []Inline) {
			for _, item := range items {
				id, existing, _, ok := d.BookmarkMarker(item)
				if ok {
					n, _ := strconv.Atoi(id)
					nextID = max(nextID, n+1)
					duplicate = duplicate || strings.EqualFold(existing, name)
				}
				if children := inlineChildren(item); children != nil {
					visit(*children)
				}
			}
		}
		visit(p.Inlines)
	})
	if duplicate {
		return nil, nil, i18n.Error("doc.parity.bookmarkDuplicate")
	}
	a, b := d.node(nil, "bookmarkStart"), d.node(nil, "bookmarkEnd")
	d.attr(&a, "id", strconv.Itoa(nextID))
	d.attr(&a, "name", name)
	d.attr(&b, "id", strconv.Itoa(nextID))
	return &RawInline{Node: a}, &RawInline{Node: b}, nil
}
