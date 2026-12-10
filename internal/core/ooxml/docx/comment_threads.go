package docx

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	threadNS      = "http://schemas.microsoft.com/office/word/2012/wordml"
	paragraphIDNS = "http://schemas.microsoft.com/office/word/2010/wordml"
	threadRel     = "http://schemas.microsoft.com/office/2011/relationships/commentsExtended"
	threadPart    = "word/commentsExtended.xml"
)

func (d *Document) ReplyToComment(id int, author, text string) int {
	parent := d.findComment(id)
	if parent == nil || parent.Reply || strings.TrimSpace(text) == "" {
		return -1
	}
	next := 0
	for _, c := range d.Comments {
		next = max(next, c.ID+1)
	}
	d.ensureCommentParagraphID(parent)
	var blocks []Block
	for _, value := range strings.Split(text, "\n") {
		p := &Paragraph{}
		p.SetText(value)
		blocks = append(blocks, p)
	}
	bindBlocks(d.commentsPart, blocks)
	c := Comment{ID: next, Author: author, Text: text, Date: time.Now().UTC().Truncate(time.Second), Blocks: blocks, Reply: true, ParentID: id}
	d.ensureCommentParagraphID(&c)
	d.Comments = append(d.Comments, c)
	d.threadDirty, d.commentsPart.dirty = true, true
	return next
}

func (d *Document) ResolveComment(id int, resolved bool) bool {
	c := d.findComment(id)
	if c == nil || c.Reply || c.Resolved == resolved {
		return false
	}
	c.Resolved = resolved
	d.ensureCommentParagraphID(c)
	d.threadDirty, d.commentsPart.dirty = true, true
	return true
}

func (d *Document) findComment(id int) *Comment {
	for i := range d.Comments {
		if d.Comments[i].ID == id {
			return &d.Comments[i]
		}
	}
	return nil
}

func (d *Document) ensureCommentParagraphID(c *Comment) {
	if c.paragraphID != "" {
		return
	}
	for candidate := uint32(0x40000000 + c.ID); ; candidate++ {
		id := fmt.Sprintf("%08X", candidate)
		used := false
		for _, existing := range d.Comments {
			if existing.paragraphID == id {
				used = true
				break
			}
		}
		if !used {
			c.paragraphID = id
			return
		}
	}
}

func (d *Document) threadPackagePart() *opc.Part {
	for _, relationship := range d.pkg.Rels(d.main.name) {
		if !relationship.External && relationship.Type == threadRel {
			return d.pkg.Part(opc.Resolve(d.main.name, relationship.Target))
		}
	}
	return nil
}

func (d *Document) readCommentThreads() {
	part := d.threadPackagePart()
	if part == nil {
		return
	}
	root, err := xmlx.Parse(part.Data())
	if err != nil {
		return
	}
	byParagraph := map[string]*Comment{}
	for i := range d.Comments {
		c := &d.Comments[i]
		if c.paragraphID != "" {
			byParagraph[c.paragraphID] = c
		}
	}
	for _, entry := range root.Elements(threadNS, "commentEx") {
		if c := byParagraph[entry.Get(threadNS, "paraId")]; c != nil {
			c.Resolved = flag(entry.Get(threadNS, "done"))
			if parent := byParagraph[entry.Get(threadNS, "paraIdParent")]; parent != nil {
				c.Reply, c.ParentID = true, parent.ID
			}
		}
	}
}

func (d *Document) writeCommentThreads(ctx context.Context) error {
	if !d.threadDirty {
		return nil
	}
	part := d.threadPackagePart()
	root := xmlx.NewElement(nil, threadNS, "w15", "commentsEx")
	original := map[string]xmlx.Node{}
	if part != nil {
		parsed, err := xmlx.Parse(part.Data())
		if err != nil {
			return err
		}
		root = *parsed
		var unknown []xmlx.Node
		for _, child := range root.Children {
			if child.Is(threadNS, "commentEx") {
				original[child.Get(threadNS, "paraId")] = child
			} else {
				unknown = append(unknown, child)
			}
		}
		root.Children = unknown
	}
	for _, c := range d.Comments {
		if c.paragraphID == "" {
			continue
		}
		n, ok := original[c.paragraphID]
		if !ok {
			n = xmlx.NewElement(&root, threadNS, "w15", "commentEx")
			n.SetAttr(threadNS, "w15", "paraId", c.paragraphID)
		}
		if c.Reply {
			if parent := d.findComment(c.ParentID); parent != nil {
				n.SetAttr(threadNS, "w15", "paraIdParent", parent.paragraphID)
			}
		}
		n.SetAttr(threadNS, "w15", "done", strconv.FormatBool(c.Resolved))
		root.Children = append(root.Children, n)
	}
	var out bytes.Buffer
	if err := root.EncodeContext(ctx, &out); err != nil {
		return err
	}
	if part == nil {
		d.pkg.AddPart(threadPart, "application/vnd.openxmlformats-officedocument.wordprocessingml.commentsExtended+xml", out.Bytes())
		d.pkg.AddRel(d.main.name, threadRel, "/"+threadPart)
	} else {
		part.SetData(out.Bytes())
	}
	return nil
}
