package docx

import (
	"fmt"
	"strconv"
	"strings"
)

type Caption struct {
	Bookmark, Label, Text string
}

func (d *Document) Captions() []Caption {
	var result []Caption
	d.walkParagraphs(func(p *Paragraph) {
		var caption Caption
		for _, inline := range p.Inlines {
			switch value := inline.(type) {
			case *RawInline:
				if value.Node.Is(d.words.word, "bookmarkStart") {
					name := value.Node.Get(d.words.word, "name")
					if caption.Bookmark == "" || strings.HasPrefix(name, "_OnePageCaption") {
						caption.Bookmark = name
					}
				}
			case *Field:
				args := strings.Fields(value.Instruction)
				if len(args) >= 2 && strings.EqualFold(args[0], "SEQ") {
					caption.Label = args[1]
				}
			}
		}
		if caption.Label != "" && caption.Bookmark != "" {
			caption.Text = p.Text()
			result = append(result, caption)
		}
	})
	return result
}

func (d *Document) NewCaption(label, text string) []Inline {
	number, bookmarkID := 1, 1
	for _, c := range d.Captions() {
		if c.Label == label {
			number++
		}
	}
	d.walkParagraphs(func(p *Paragraph) {
		for _, inline := range p.Inlines {
			if raw, ok := inline.(*RawInline); ok && raw.Node.Is(d.words.word, "bookmarkStart") {
				bookmarkID = max(bookmarkID, raw.Node.Int(d.words.word, "id")+1)
			}
		}
	})
	start, end := d.node(nil, "bookmarkStart"), d.node(nil, "bookmarkEnd")
	d.attr(&start, "id", strconv.Itoa(bookmarkID))
	d.attr(&end, "id", strconv.Itoa(bookmarkID))
	d.attr(&start, "name", fmt.Sprintf("_OnePageCaption%d", bookmarkID))
	return []Inline{
		&RawInline{Node: start}, &Run{Text: label + " "},
		&Field{Kind: "simple", Instruction: "SEQ " + label, Inlines: []Inline{&Run{Text: strconv.Itoa(number)}}},
		&Run{Text: " " + text}, &RawInline{Node: end},
	}
}

func (d *Document) ReferenceText(bookmark string) string {
	for _, caption := range d.Captions() {
		if caption.Bookmark == bookmark {
			return caption.Text
		}
	}
	return ""
}

func (d *Document) CrossReference(bookmark string) *Field {
	text := d.ReferenceText(bookmark)
	if text == "" {
		return nil
	}
	return &Field{Kind: "simple", Instruction: "REF " + bookmark + " \\h", Inlines: []Inline{&Run{Text: text}}}
}
