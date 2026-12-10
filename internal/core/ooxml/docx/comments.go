package docx

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/xmlx"
)

// RangeRef uses zero-based body block and inline boundaries. Comment markers
// do not count as inlines. The end boundary is exclusive.
type RangeRef struct {
	StartBlock, StartInline int
	EndBlock, EndInline     int
}

func (d *Document) readComments(part *partState) {
	d.commentsPart = part
	ns := d.words.word
	for _, n := range part.root.Elements(ns, "comment") {
		blocks := d.readBlocks(n, part)
		paragraphs := n.Elements(ns, "p")
		id := ""
		if len(paragraphs) > 0 {
			id = paragraphs[len(paragraphs)-1].Get(paragraphIDNS, "paraId")
		}
		d.Comments = append(d.Comments, Comment{ID: n.Int(ns, "id"), Author: n.Get(ns, "author"),
			Date: readDate(n.Get(ns, "date")), Text: blocksText(blocks), Blocks: blocks, paragraphID: id})
	}
	part.render = func() xmlx.Node {
		originals := make(map[int]*xmlx.Node)
		for _, n := range part.root.Elements(ns, "comment") {
			originals[n.Int(ns, "id")] = n
		}
		nodes := make([]xmlx.Node, 0, len(d.Comments))
		for _, c := range d.Comments {
			n := originals[c.ID]
			if n == nil {
				fresh := d.node(part.root, "comment")
				d.attr(&fresh, "id", strconv.Itoa(c.ID))
				d.attr(&fresh, "author", c.Author)
				d.attr(&fresh, "date", c.Date.Format(time.RFC3339))
				n = &fresh
			}
			node := d.writeBlocks(n, c.Blocks)
			if c.paragraphID != "" {
				paragraphs := node.Elements(ns, "p")
				if len(paragraphs) > 0 {
					paragraphs[len(paragraphs)-1].SetAttr(paragraphIDNS, "w14", "paraId", c.paragraphID)
				}
			}
			nodes = append(nodes, node)
		}
		return replaceSequence(part.root, func(n *xmlx.Node) bool { return n.Is(ns, "comment") }, nodes, "")
	}
}

// AddComment adds a classic Word comment to a range bounded by body
// paragraphs. It returns -1 for an invalid range.
func (d *Document) AddComment(anchor RangeRef, author, text string) int {
	start, startIndex := d.commentPosition(anchor.StartBlock, anchor.StartInline)
	end, endIndex := d.commentPosition(anchor.EndBlock, anchor.EndInline)
	if start == nil || end == nil || anchor.StartBlock > anchor.EndBlock ||
		(anchor.StartBlock == anchor.EndBlock && anchor.StartInline > anchor.EndInline) {
		return -1
	}
	if d.commentsPart == nil {
		d.readComments(d.addRelatedPart("comments", "comments", "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"))
	}
	id := 0
	for _, c := range d.Comments {
		id = max(id, c.ID+1)
	}
	d.walkParagraphs(func(p *Paragraph) {
		walkInlines(p.Inlines, func(in Inline) {
			if r, ok := in.(*CommentRange); ok {
				id = max(id, r.ID+1)
			}
		})
	})
	end.Inlines = slices.Insert(end.Inlines, endIndex,
		Inline(&CommentRange{ID: id, Kind: "end"}), Inline(&CommentRange{ID: id, Kind: "reference"}))
	start.Inlines = slices.Insert(start.Inlines, startIndex, Inline(&CommentRange{ID: id, Kind: "start"}))
	start.state.touch()
	end.state.touch()
	var content []Block
	for _, line := range strings.Split(text, "\n") {
		p := &Paragraph{}
		p.SetText(line)
		content = append(content, p)
	}
	bindBlocks(d.commentsPart, content)
	d.Comments = append(d.Comments, Comment{ID: id, Author: author, Text: text, Date: time.Now().UTC().Truncate(time.Second),
		Anchor: anchor, Anchored: true, Blocks: content})
	d.commentsPart.dirty = true
	return id
}

func (d *Document) commentPosition(block, inline int) (*Paragraph, int) {
	if block < 0 || block >= len(d.Body) || inline < 0 {
		return nil, 0
	}
	p, ok := d.Body[block].(*Paragraph)
	if !ok {
		return nil, 0
	}
	boundary := 0
	for i, n := range p.Inlines {
		if _, marker := n.(*CommentRange); marker {
			continue
		}
		if boundary == inline {
			return p, i
		}
		boundary++
	}
	if boundary == inline {
		return p, len(p.Inlines)
	}
	return nil, 0
}

func (d *Document) refreshAnchors() {
	type position struct{ block, inline int }
	starts, ends := map[int]position{}, map[int]position{}
	for i, block := range d.Body {
		p, ok := block.(*Paragraph)
		if !ok {
			continue
		}
		offset := 0
		for _, in := range p.Inlines {
			if marker, ok := in.(*CommentRange); ok {
				switch marker.Kind {
				case "start":
					starts[marker.ID] = position{i, offset}
				case "end":
					ends[marker.ID] = position{i, offset}
				case "reference":
					if _, found := ends[marker.ID]; !found {
						ends[marker.ID] = position{i, offset}
					}
				}
			} else {
				offset++
			}
		}
	}
	for i := range d.Comments {
		c := &d.Comments[i]
		end, ok := ends[c.ID]
		if !ok {
			continue
		}
		start, ok := starts[c.ID]
		if !ok {
			start = end
		}
		c.Anchor = RangeRef{StartBlock: start.block, StartInline: start.inline, EndBlock: end.block, EndInline: end.inline}
		c.Anchored = true
	}
}

// DeleteComment removes a classic comment and its supported anchor markers.
func (d *Document) DeleteComment(id int) {
	if d.commentsPart == nil {
		return
	}
	d.threadDirty = d.threadDirty || d.threadPackagePart() != nil
	d.Comments = slices.DeleteFunc(d.Comments, func(c Comment) bool { return c.ID == id || c.Reply && c.ParentID == id })
	d.commentsPart.dirty = true
	d.walkParagraphs(func(p *Paragraph) {
		if removeMarkers(&p.Inlines, id) {
			p.state.touch()
		}
	})
}

func removeMarkers(inlines *[]Inline, id int) bool {
	changed := false
	*inlines = slices.DeleteFunc(*inlines, func(in Inline) bool {
		marker, ok := in.(*CommentRange)
		if ok && marker.ID == id {
			changed = true
			return true
		}
		if children := inlineChildren(in); children != nil && removeMarkers(children, id) {
			changed = true
		}
		return false
	})
	return changed
}
