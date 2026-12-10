package docx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

// New creates an empty Word document with a default page section.
func New() *Document {
	p := opc.New()
	d := emptyDocument(p)
	const name = "word/document.xml"
	data := []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="` + d.words.word +
		`" xmlns:r="` + d.words.rel + `"><w:body><w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="720" w:footer="720" w:gutter="0"/></w:sectPr></w:body></w:document>`)
	p.AddPart(name, mainContentType, data)
	p.AddRel("", d.words.rel+"/officeDocument", name)
	d.main, _ = d.readPart(context.Background(), name)
	d.initMain(d.main.root.Child(d.words.word, "body"))
	return d
}

// Save writes the document to path using an atomic replacement.
func (d *Document) Save(ctx context.Context, path string) error {
	return d.SaveWithPassword(ctx, path, "")
}

func (d *Document) SaveWithPassword(ctx context.Context, path, password string) error {
	if err := d.prepareSave(ctx); err != nil {
		return err
	}
	if password != "" {
		return agile.Save(ctx, path, password, func(w io.Writer) error { return d.pkg.SaveContext(ctx, w) })
	}
	return opc.SaveFileContext(ctx, path, d.pkg)
}

// Snapshot makes an independent, in-memory copy with the current edits.
func (d *Document) Snapshot(ctx context.Context) (*Document, error) {
	if err := d.prepareSave(ctx); err != nil {
		return nil, err
	}
	var data bytes.Buffer
	if err := d.pkg.SaveContext(ctx, &data); err != nil {
		return nil, err
	}
	pkg, err := opc.OpenContext(ctx, bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		return nil, err
	}
	return readDocumentPackage(ctx, pkg)
}

func (d *Document) prepareSave(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.main == nil {
		return fmt.Errorf("uninitialized document")
	}
	if err := d.writeCommentThreads(ctx); err != nil {
		return err
	}
	for _, part := range d.parts {
		if !part.dirty || part.render == nil {
			continue
		}
		var out bytes.Buffer
		root := part.render()
		if err := root.EncodeContext(ctx, &out); err != nil {
			return fmt.Errorf("%s: %w", part.name, err)
		}
		d.pkg.Part(part.name).SetData(out.Bytes())
	}
	return nil
}

// AddImage adds image bytes and a relationship scoped to the main document.
// Attach the returned relationship to an Image inline to display it.
func (d *Document) AddImage(data []byte, ext string) string {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	kinds := map[string]string{"jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png", "gif": "image/gif",
		"bmp": "image/bmp", "tif": "image/tiff", "tiff": "image/tiff", "svg": "image/svg+xml", "emf": "image/x-emf", "wmf": "image/x-wmf", "webp": "image/webp"}
	if kinds[ext] == "" || len(data) == 0 || d.main == nil {
		return ""
	}
	for {
		name := path.Join(path.Dir(d.main.name), "media", fmt.Sprintf("image%d.%s", d.nextImage, ext))
		d.nextImage++
		if d.pkg.Part(name) == nil {
			d.pkg.AddPart(name, kinds[ext], data)
			target := (&url.URL{Path: "/" + name}).EscapedPath()
			id := d.pkg.AddRel(d.main.name, d.words.rel+"/image", target)
			if id != "" {
				d.main.dirty = true
			}
			return id
		}
	}
}

func (d *Document) node(parent *xmlx.Node, name string) xmlx.Node {
	return xmlx.NewElement(parent, d.words.word, "w", name)
}

func (d *Document) attr(n *xmlx.Node, name, value string) {
	n.SetAttr(d.words.word, "w", name, value)
}

func (d *Document) val(parent *xmlx.Node, name, value string) xmlx.Node {
	n := d.node(parent, name)
	d.attr(&n, "val", value)
	return n
}

func replaceChild(parent, old *xmlx.Node, n xmlx.Node) {
	for i := range parent.Children {
		if &parent.Children[i] == old {
			parent.Children = slices.Clone(parent.Children)
			parent.Children[i] = n
			return
		}
	}
	parent.Children = append(slices.Clone(parent.Children), n)
}

// replaceSequence replaces modeled element slots while keeping XML whitespace,
// comments and unmodeled structural siblings at their original boundaries.
func replaceSequence(parent *xmlx.Node, modeled func(*xmlx.Node) bool, next []xmlx.Node, before string) xmlx.Node {
	out := *parent
	last := -1
	for i := range parent.Children {
		if modeled(&parent.Children[i]) {
			last = i
		}
	}
	out.Children = make([]xmlx.Node, 0, len(parent.Children)+len(next))
	for i := range parent.Children {
		item := &parent.Children[i]
		switch {
		case modeled(item):
			if len(next) != 0 {
				out.Children = append(out.Children, next[0])
				next = next[1:]
			}
			if i == last {
				out.Children = append(out.Children, next...)
				next = nil
			}
		default:
			if last == -1 && item.Kind == xmlx.Element && item.Name.Local == before {
				out.Children = append(out.Children, next...)
				next = nil
			}
			out.Children = append(out.Children, *item)
		}
	}
	out.Children = append(out.Children, next...)
	return out
}

func (d *Document) writeBlocks(parent *xmlx.Node, blocks []Block, skip ...string) xmlx.Node {
	out := make([]xmlx.Node, 0, len(blocks))
	for _, b := range blocks {
		switch b := b.(type) {
		case *Paragraph:
			out = append(out, d.writeParagraph(parent, b))
		case *Table:
			out = append(out, d.writeTable(parent, b))
		case *SDT:
			out = append(out, d.writeSDT(parent, b))
		case *RawBlock:
			out = append(out, b.Node)
		}
	}
	before := ""
	if slices.Contains(skip, "sectPr") {
		before = "sectPr"
	}
	return replaceSequence(parent, func(n *xmlx.Node) bool { return d.modeledChild(n, skip) }, out, before)
}

func (d *Document) writeParagraph(parent *xmlx.Node, p *Paragraph) xmlx.Node {
	n := p.state.source
	if n == nil {
		fresh := d.node(parent, "p")
		if props := d.writeParaProps(&fresh, p.Props); len(props.Children) != 0 || len(props.Attr) != 0 {
			fresh.Children = append(fresh.Children, props)
		}
		n = &fresh
	}
	out := d.writeInlines(n, p.Inlines, false, "pPr")
	if p.state.source != nil && p.state.dirty {
		old := out.Child(d.words.word, "pPr")
		if !reflect.DeepEqual(d.readParaProps(old), p.Props) {
			props := d.writeParaProps(&out, p.Props)
			if old != nil {
				props = d.mergeParagraphXML(old, props)
				replaceChild(&out, old, props)
			} else {
				out.Children = append([]xmlx.Node{props}, out.Children...)
			}
		}
	}
	d.writeParagraphEndDeletion(&out, p)
	return out
}

func (d *Document) writeSDT(parent *xmlx.Node, s *SDT) xmlx.Node {
	n := s.state.source
	if n == nil {
		fresh := d.node(parent, "sdt")
		props := d.node(&fresh, "sdtPr")
		if s.Alias != "" {
			props.Children = append(props.Children, d.val(&props, "alias", s.Alias))
		}
		if s.Tag != "" {
			props.Children = append(props.Children, d.val(&props, "tag", s.Tag))
		}
		if s.Gallery != "" {
			obj := d.node(&props, "docPartObj")
			obj.Children = append(obj.Children, d.val(&obj, "docPartGallery", s.Gallery))
			props.Children = append(props.Children, obj)
		}
		fresh.Children = append(fresh.Children, props)
		n = &fresh
	}
	out := *n
	content := n.Child(d.words.word, "sdtContent")
	if content != nil {
		replaceChild(&out, content, d.writeBlocks(content, s.Blocks))
	} else if len(s.Blocks) > 0 {
		fresh := d.node(n, "sdtContent")
		replaceChild(&out, nil, d.writeBlocks(&fresh, s.Blocks))
	}
	return out
}

func (d *Document) writeInlines(parent *xmlx.Node, inlines []Inline, deleted bool, skip ...string) xmlx.Node {
	out := make([]xmlx.Node, 0, len(inlines))
	for _, in := range inlines {
		out = append(out, d.writeInline(parent, in, deleted))
	}
	return replaceSequence(parent, func(n *xmlx.Node) bool { return d.modeledChild(n, skip) }, out, "")
}

func (d *Document) writeInline(parent *xmlx.Node, inline Inline, deleted bool) xmlx.Node {
	switch v := inline.(type) {
	case *Run:
		if v.Ruby != "" || v.Enclosure != "" {
			return d.writeChineseRun(parent, v, deleted)
		}
		return d.writeRun(parent, v, deleted)
	case *RawInline:
		return v.Node
	case *Attachment:
		return d.writeAttachment(parent, v)
	case *WordArt:
		return d.writeWordArt(parent, v)
	case *Equation:
		return v.Node
	case *Ins:
		return d.writeRevision(parent, v, "ins", deleted)
	case *Del:
		return d.writeRevision(parent, (*Ins)(v), "del", true)
	case *Hyperlink:
		n := originalOr(v.state.source, d.node(parent, "hyperlink"))
		if v.state.source == nil {
			if v.RelID != "" {
				n.SetAttr(d.words.rel, "r", "id", v.RelID)
			}
			if v.Anchor != "" {
				d.attr(&n, "anchor", v.Anchor)
			}
		}
		return d.writeInlines(&n, v.Inlines, deleted)
	case *Field:
		if v.Kind == "sdt" {
			n := originalOr(v.state.source, d.node(parent, "sdt"))
			content := n.Child(d.words.word, "sdtContent")
			fresh := originalOr(content, d.node(&n, "sdtContent"))
			replaceChild(&n, content, d.writeInlines(&fresh, v.Inlines, deleted))
			return n
		}
		if v.Kind == "simple" || v.Kind == "" {
			n := originalOr(v.state.source, d.node(parent, "fldSimple"))
			if v.state.source == nil {
				d.attr(&n, "instr", v.Instruction)
			}
			return d.writeInlines(&n, v.Inlines, deleted)
		}
		if v.state.source != nil {
			return *v.state.source
		}
		run := d.node(parent, "r")
		child := d.node(&run, "fldChar")
		if v.Kind == "instruction" {
			child = d.node(&run, "instrText")
			child.SetAttr(xmlx.XMLNamespace, "xml", "space", "preserve")
			child.SetText(v.Instruction)
		} else {
			d.attr(&child, "fldCharType", v.Kind)
		}
		run.Children = append(run.Children, child)
		return run
	case *FootnoteRef:
		if v.state.source != nil {
			return *v.state.source
		}
		name := "footnoteReference"
		if v.Endnote {
			name = "endnoteReference"
		}
		return d.writeRef(parent, name, v.ID, true)
	case *CommentRange:
		if v.state.source != nil {
			return *v.state.source
		}
		switch v.Kind {
		case "start":
			return d.writeRef(parent, "commentRangeStart", v.ID, false)
		case "end":
			return d.writeRef(parent, "commentRangeEnd", v.ID, false)
		default:
			return d.writeRef(parent, "commentReference", v.ID, true)
		}
	case *Image:
		if v.SmartArt != nil && v.state.source != nil {
			return d.writeSmartArt(v.state.source, v.SmartArt)
		}
		if v.state.source != nil {
			return *v.state.source
		}
		return d.writeImage(parent, v)
	case *TextBox:
		return d.writeTextBox(parent, v)
	default:
		panic(fmt.Sprintf("unsupported inline %T", inline))
	}
}

func originalOr(original *xmlx.Node, fresh xmlx.Node) xmlx.Node {
	if original != nil {
		return *original
	}
	return fresh
}

func (d *Document) writeRef(parent *xmlx.Node, name string, id int, inRun bool) xmlx.Node {
	if inRun {
		r := d.node(parent, "r")
		r.Children = append(r.Children, d.writeRef(&r, name, id, false))
		return r
	}
	n := d.node(parent, name)
	d.attr(&n, "id", strconv.Itoa(id))
	return n
}

func (d *Document) writeRevision(parent *xmlx.Node, rev *Ins, kind string, deleted bool) xmlx.Node {
	n := originalOr(rev.state.source, d.node(parent, kind))
	if rev.state.source == nil {
		d.attr(&n, "id", strconv.Itoa(rev.ID))
		d.attr(&n, "author", rev.Author)
		if !rev.Date.IsZero() {
			d.attr(&n, "date", rev.Date.Format(time.RFC3339Nano))
		}
	}
	return d.writeInlines(&n, rev.Inlines, deleted)
}

func (d *Document) writeRun(parent *xmlx.Node, r *Run, deleted bool) xmlx.Node {
	ns := d.words.word
	n := originalOr(r.state.source, d.node(parent, "r"))
	if r.state.source == nil || r.state.dirty {
		oldProps := n.Child(ns, "rPr")
		before := d.readRunProps(oldProps)
		if before != r.Props || r.formatDirty {
			props := d.writeRunProps(&n, oldProps, before, r.Props)
			if r.formatDirty {
				props = d.writeFormatChange(&n, &props, oldProps, r)
			}
			if oldProps != nil {
				replaceChild(&n, oldProps, props)
			} else {
				n.Children = append([]xmlx.Node{props}, n.Children...)
			}
		}
	}
	if r.state.source == nil || r.textDirty {
		d.writeRunText(&n, r, deleted)
	} else {
		// Conversion for an insertion into, or promotion out of, a deletion
		// wrapper changes only the names of the textual tokens.
		n.Children = renameDeletionText(n.Children, ns, deleted)
	}
	return n
}

func (d *Document) writeRunText(n *xmlx.Node, r *Run, deleted bool) {
	ns := d.words.word
	textTag := "t"
	if deleted {
		textTag = "delText"
	}
	var content []xmlx.Node
	var template *xmlx.Node
	for i := range n.Children {
		if child := &n.Children[i]; child.Is(ns, "t") || child.Is(ns, "delText") {
			template = child
			break
		}
	}
	appendText := func(text string) {
		if text == "" && (template == nil || len(content) != 0) {
			return
		}
		t := d.node(n, textTag)
		if template != nil {
			t = *template
			t.Name.Local = textTag
			template = nil
		}
		t.SetText(text)
		if strings.TrimSpace(text) != text {
			t.SetAttr(xmlx.XMLNamespace, "xml", "space", "preserve")
		}
		content = append(content, t)
	}
	text := r.Text
	if r.state.source == nil {
		if r.Tab && !strings.Contains(text, "\t") {
			text += "\t"
		}
		if r.Break && !strings.Contains(text, "\n") {
			text += "\n"
		}
	}
	offset := 0
	for {
		i := strings.IndexAny(text, "\t\n")
		if i < 0 {
			appendText(text)
			break
		}
		appendText(text[:i])
		kind := "tab"
		if text[i] == '\n' {
			kind = "br"
		}
		item := d.node(n, kind)
		offset += utf8.RuneCountInString(text[:i])
		if kind == "br" && r.BreakTypes[offset] != "" {
			d.attr(&item, "type", r.BreakTypes[offset])
		}
		offset++
		content = append(content, item)
		text = text[i+1:]
	}
	used := false
	children := make([]xmlx.Node, 0, len(n.Children)+len(content))
	for _, child := range n.Children {
		switch {
		case child.Is(ns, "t"), child.Is(ns, "delText"), child.Is(ns, "tab"), child.Is(ns, "br"), child.Is(ns, "cr"):
			if !used {
				children = append(children, content...)
				used = true
			} else if child.Is(ns, "t") || child.Is(ns, "delText") {
				child.SetText("")
				children = append(children, child)
			}
		default:
			children = append(children, child)
		}
	}
	if !used {
		children = append(children, content...)
	}
	n.Children = children
}
