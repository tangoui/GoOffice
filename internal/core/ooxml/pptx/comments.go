package pptx

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/xmlx"
)

type Comment struct {
	Author, Text string
	Date         time.Time
	X, Y         int
}

func (s *Slide) DeleteComment(index int) error {
	if s.pres == nil || index < 0 {
		return fmt.Errorf("comment index %d is out of range", index)
	}
	p := s.pres
	name := p.related(s.part, "comments", "")
	if name == "" {
		return fmt.Errorf("comment index %d is out of range", index)
	}
	root, err := p.readPart(context.Background(), name)
	if err != nil {
		return err
	}
	for i, node := range root.Children {
		if !node.Is(p.p, "cm") {
			continue
		}
		if index == 0 {
			root.Children = slices.Delete(root.Children, i, i+1)
			var data bytes.Buffer
			if err := root.Encode(&data); err != nil {
				return err
			}
			p.pkg.Part(name).SetData(data.Bytes())
			return nil
		}
		index--
	}
	return fmt.Errorf("comment index is out of range")
}

func (s *Slide) Comments() ([]Comment, error) {
	p := s.pres
	if p == nil {
		return nil, nil
	}
	name := p.related(s.part, "comments", "")
	if name == "" {
		return nil, nil
	}
	ctx := context.Background()
	root, err := p.readPart(ctx, name)
	if err != nil {
		return nil, err
	}
	authors, err := p.commentAuthors(ctx)
	if err != nil {
		return nil, err
	}
	var out []Comment
	for _, node := range root.Elements(p.p, "cm") {
		when, _ := time.Parse(time.RFC3339Nano, node.Get("", "dt"))
		pos := node.Child(p.p, "pos")
		out = append(out, Comment{Author: authors[node.Int("", "authorId")], Text: node.Child(p.p, "text").Content(),
			Date: when, X: pos.Int("", "x"), Y: pos.Int("", "y")})
	}
	return out, nil
}

func (p *Presentation) commentAuthors(ctx context.Context) (map[int]string, error) {
	authors := map[int]string{}
	if name := p.related(p.main, "commentAuthors", ""); name != "" {
		root, err := p.readPart(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, author := range root.Elements(p.p, "cmAuthor") {
			authors[author.Int("", "id")] = author.Get("", "name")
		}
	}
	return authors, nil
}

func (s *Slide) AddComment(author, text string, x, y int, date time.Time) error {
	text = strings.TrimSpace(text)
	if s.pres == nil || text == "" || author == "" {
		return fmt.Errorf("请输入批注内容")
	}
	p := s.pres
	ctx := context.Background()
	authorsPart := p.related(p.main, "commentAuthors", "")
	authors, err := p.xmlList(ctx, authorsPart, "cmAuthorLst")
	if err != nil {
		return err
	}
	var editor *xmlx.Node
	nextID := 0
	for _, node := range authors.Elements(p.p, "cmAuthor") {
		nextID = max(nextID, node.Int("", "id")+1)
		if node.Get("", "name") == author {
			editor = node
		}
	}
	if editor == nil {
		item := p.node(authors, "cmAuthor")
		item.SetAttr("", "", "id", strconv.Itoa(nextID))
		item.SetAttr("", "", "clrIdx", strconv.Itoa(nextID))
		item.SetAttr("", "", "name", author)
		initial := []rune(author)[0]
		item.SetAttr("", "", "initials", string(initial))
		authors.Children = append(authors.Children, item)
		editor = &authors.Children[len(authors.Children)-1]
	}
	index := editor.Int("", "lastIdx") + 1
	editor.SetAttr("", "", "lastIdx", strconv.Itoa(index))
	commentsPart := p.related(s.part, "comments", "")
	comments, err := p.xmlList(ctx, commentsPart, "cmLst")
	if err != nil {
		return err
	}
	item := p.node(comments, "cm")
	item.SetAttr("", "", "authorId", editor.Get("", "id"))
	item.SetAttr("", "", "idx", strconv.Itoa(index))
	item.SetAttr("", "", "dt", date.UTC().Format(time.RFC3339Nano))
	pos := p.node(&item, "pos")
	pos.SetAttr("", "", "x", strconv.Itoa(x))
	pos.SetAttr("", "", "y", strconv.Itoa(y))
	value := p.node(&item, "text")
	value.SetText(text)
	item.Children = []xmlx.Node{pos, value}
	comments.Children = append(comments.Children, item)
	var commentData, authorData bytes.Buffer
	if err := comments.Encode(&commentData); err != nil {
		return err
	}
	if err := authors.Encode(&authorData); err != nil {
		return err
	}
	base := path.Dir(p.main)
	if authorsPart == "" {
		authorsPart = path.Join(base, "commentAuthors.xml")
		p.pkg.AddPart(authorsPart, pptContentType+"commentAuthors+xml", authorData.Bytes())
		p.pkg.AddRel(p.main, p.r+"/commentAuthors", partTarget(authorsPart))
	} else {
		p.pkg.Part(authorsPart).SetData(authorData.Bytes())
	}
	if commentsPart == "" {
		counter := s.id
		commentsPart = p.newPartName("comments", "comment", &counter)
		p.pkg.AddPart(commentsPart, pptContentType+"comments+xml", commentData.Bytes())
		p.pkg.AddRel(s.part, p.r+"/comments", partTarget(commentsPart))
	} else {
		p.pkg.Part(commentsPart).SetData(commentData.Bytes())
	}
	return nil
}

func (p *Presentation) xmlList(ctx context.Context, part, tag string) (*xmlx.Node, error) {
	if part != "" {
		return p.readPart(ctx, part)
	}
	node := xmlx.NewElement(nil, p.p, "p", tag)
	return &node, nil
}

// ClearComments removes all legacy comments from the supplied slides.
// Build every changed part first so malformed XML cannot leave a partial edit.
func (p *Presentation) ClearComments(slides []*Slide) (int, error) {
	parts := make(map[string][]byte)
	total := 0
	for _, slide := range slides {
		if slide.pres != p {
			continue
		}
		name := p.related(slide.part, "comments", "")
		if name == "" || parts[name] != nil {
			continue
		}
		root, err := p.readPart(context.Background(), name)
		if err != nil {
			return 0, err
		}
		count := len(root.Elements(p.p, "cm"))
		if count == 0 {
			continue
		}
		root.Children = slices.DeleteFunc(root.Children, func(n xmlx.Node) bool { return n.Is(p.p, "cm") })
		var data bytes.Buffer
		if err := root.Encode(&data); err != nil {
			return 0, err
		}
		parts[name] = data.Bytes()
		total += count
	}
	for name, data := range parts {
		p.pkg.Part(name).SetData(data)
	}
	return total, nil
}
