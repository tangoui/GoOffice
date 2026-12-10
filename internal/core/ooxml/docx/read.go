package docx

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/agile"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
)

var transitional = namespaces{
	word:      "http://schemas.openxmlformats.org/wordprocessingml/2006/main",
	rel:       strings.TrimSuffix(opc.OfficeRel, "/"),
	draw:      dml.Namespace,
	placement: "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing",
}

var strict = namespaces{
	word:      "http://purl.oclc.org/ooxml/wordprocessingml/main",
	rel:       "http://purl.oclc.org/ooxml/officeDocument/relationships",
	draw:      dml.StrictNamespace,
	placement: "http://purl.oclc.org/ooxml/drawingml/wordprocessingDrawing",
}

const mainContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"

func emptyDocument(p *opc.Package) *Document {
	return &Document{
		pkg: p, words: transitional, nextImage: 1,
		Headers: map[string][]Block{}, Footers: map[string][]Block{},
		Footnotes: map[int][]Block{}, Endnotes: map[int][]Block{},
	}
}

// Open reads a Word document without modifying its source file.
func Open(ctx context.Context, filename string) (*Document, error) {
	return OpenWithPassword(ctx, filename, "")
}

func OpenWithPassword(ctx context.Context, filename, password string) (*Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	reader, size, err := agile.Reader(ctx, file, info.Size(), password)
	if err != nil {
		return nil, err
	}
	p, err := opc.OpenContext(ctx, reader, size)
	if err != nil {
		return nil, err
	}
	return readDocumentPackage(ctx, p)
}

func readDocumentPackage(ctx context.Context, p *opc.Package) (*Document, error) {
	d := emptyDocument(p)
	var err error
	for _, rel := range p.Rels("") {
		if !rel.External && (rel.Type == transitional.rel+"/officeDocument" || rel.Type == strict.rel+"/officeDocument") {
			d.main, err = d.readPart(ctx, opc.Resolve("", rel.Target))
			break
		}
	}
	if err != nil {
		return nil, err
	}
	if d.main == nil {
		return nil, fmt.Errorf("_rels/.rels: missing officeDocument relationship")
	}
	if d.main.root.Is(strict.word, "document") {
		d.words = strict
	}
	body := d.main.root.Child(d.words.word, "body")
	if !d.main.root.Is(d.words.word, "document") || body == nil {
		return nil, fmt.Errorf("%s: expected Word document body", d.main.name)
	}
	d.initMain(body)
	for _, rel := range p.Rels(d.main.name) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if rel.External || !strings.HasPrefix(rel.Type, d.words.rel+"/") {
			continue
		}
		kind := strings.TrimPrefix(rel.Type, d.words.rel+"/")
		switch kind {
		case "styles", "numbering", "settings", "header", "footer", "footnotes", "endnotes", "comments":
			part, err := d.readPart(ctx, opc.Resolve(d.main.name, rel.Target))
			if err != nil {
				return nil, err
			}
			d.loadRelated(part, kind, rel.ID)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.refreshAnchors()
	d.readCommentThreads()
	return d, nil
}

func (d *Document) readPart(ctx context.Context, name string) (*partState, error) {
	root, err := xmlx.ParseContext(ctx, d.pkg.Part(name).Data())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	part := &partState{name: name, root: root, doc: d}
	d.parts = append(d.parts, part)
	return part, nil
}

func (d *Document) initMain(body *xmlx.Node) {
	word := d.words.word
	d.PageBackground = d.main.root.Child(word, "background").Get(word, "color")
	d.Body = d.readBlocks(body, d.main, "sectPr")
	blockEnd := 0
	for i := range body.Children {
		child := &body.Children[i]
		if child.Is(word, "sectPr") {
			d.Sections = append(d.Sections, d.readSection(child))
			continue
		}
		if child.Kind == xmlx.Element {
			blockEnd++
		}
		if child.Is(word, "p") {
			if section := child.Child(word, "pPr").Child(word, "sectPr"); section != nil {
				parsed := d.readSection(section)
				parsed.EndBlock = blockEnd
				d.Sections = append(d.Sections, parsed)
			}
		}
	}
	d.main.render = func() xmlx.Node {
		root := *d.main.root
		replacement := d.writeBlocks(body, d.Body, "sectPr")
		replacement = d.writeSections(&replacement)
		replaceChild(&root, body, replacement)
		d.writePageBackground(&root)
		return root
	}
}

func (d *Document) loadRelated(part *partState, kind, id string) {
	root := part.root
	switch kind {
	case "styles":
		d.Styles = d.readStyles(root)
	case "numbering":
		d.Numbering = d.readNumbering(root)
	case "settings":
		d.settingsPart = part
		d.initSettingsWriter(part)
		d.Settings = Settings{TrackChanges: on(root.Child(d.words.word, "trackRevisions"), d.words.word),
			FootnoteNumbering:   d.readNoteNumbering(root, "footnotePr"),
			EndnoteNumbering:    d.readNoteNumbering(root, "endnotePr"),
			DefaultTabStopTwips: root.Child(d.words.word, "defaultTabStop").Int(d.words.word, "val"),
			EvenAndOddHeaders:   on(root.Child(d.words.word, "evenAndOddHeaders"), d.words.word)}
		lock := root.Child(d.words.word, "documentProtection")
		d.Settings.ReadOnly = flag(lock.Get(d.words.word, "enforcement"))
		d.Settings.RestrictionPassword = lock.Get(d.words.word, "hash") != "" || lock.Get(d.words.word, "hashValue") != "" || lock.Get(d.words.word, "password") != ""
	case "header", "footer":
		container := d.Headers
		if kind == "footer" {
			container = d.Footers
		}
		container[id] = d.readBlocks(root, part)
		part.render = func() xmlx.Node { return d.writeBlocks(root, container[id]) }
	case "footnotes", "endnotes":
		container := d.Footnotes
		if kind == "endnotes" {
			container = d.Endnotes
		}
		d.readNotes(part, strings.TrimSuffix(kind, "s"), container)
	case "comments":
		d.readComments(part)
	}
}

func (d *Document) readNotes(part *partState, kind string, notes map[int][]Block) {
	ns := d.words.word
	for _, n := range part.root.Elements(ns, kind) {
		notes[n.Int(ns, "id")] = d.readBlocks(n, part)
	}
	part.render = func() xmlx.Node {
		root := *part.root
		root.Children = slices.Clone(root.Children)
		for i := range root.Children {
			if n := &root.Children[i]; n.Is(ns, kind) {
				*n = d.writeBlocks(n, notes[n.Int(ns, "id")])
			}
		}
		return root
	}
}

func blocksText(blocks []Block) string {
	var paras []string
	for _, block := range blocks {
		if p, ok := block.(*Paragraph); ok {
			paras = append(paras, p.Text())
		}
	}
	return strings.Join(paras, "\n")
}

func readDate(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func (d *Document) modeledChild(n *xmlx.Node, skip []string) bool {
	return n.Kind == xmlx.Element && !(n.Namespace() == d.words.word && slices.Contains(skip, n.Name.Local))
}

func (d *Document) readBlocks(parent *xmlx.Node, part *partState, skip ...string) []Block {
	if parent == nil {
		return nil
	}
	var blocks []Block
	ns := d.words.word
	for i := range parent.Children {
		n := &parent.Children[i]
		if !d.modeledChild(n, skip) {
			continue
		}
		state := nodeState{source: n, part: part}
		switch {
		case n.Is(ns, "p"):
			p := &Paragraph{Props: d.readParaProps(n.Child(ns, "pPr")), state: state}
			if end := n.Child(ns, "pPr").Child(ns, "rPr").Child(ns, "del"); end != nil {
				p.EndDeletion = &Revision{ID: end.Int(ns, "id"), Kind: RevisionDelete, Author: end.Get(ns, "author"), Date: readDate(end.Get(ns, "date"))}
			}
			p.Inlines = d.readInlines(n, part, "pPr")
			for _, item := range p.Inlines {
				if raw, ok := item.(*RawInline); ok {
					p.Raw = append(p.Raw, raw.Node)
				}
			}
			blocks = append(blocks, p)
		case n.Is(ns, "tbl"):
			blocks = append(blocks, d.readTable(n, part))
		case n.Is(ns, "sdt"):
			props := n.Child(ns, "sdtPr")
			blocks = append(blocks, &SDT{state: state,
				Alias: props.Child(ns, "alias").Get(ns, "val"), Tag: props.Child(ns, "tag").Get(ns, "val"),
				Gallery: props.Child(ns, "docPartObj").Child(ns, "docPartGallery").Get(ns, "val"),
				Blocks:  d.readBlocks(n.Child(ns, "sdtContent"), part)})
		default:
			blocks = append(blocks, &RawBlock{Node: *n})
		}
	}
	return blocks
}

func (d *Document) readInlines(parent *xmlx.Node, part *partState, skip ...string) []Inline {
	var inlines []Inline
	for i := range parent.Children {
		n := &parent.Children[i]
		if d.modeledChild(n, skip) {
			inlines = append(inlines, d.readInline(n, part))
		}
	}
	return inlines
}

func (d *Document) readInline(n *xmlx.Node, part *partState) Inline {
	ns := d.words.word
	state := nodeState{source: n, part: part}
	if eq := readEquation(n); eq != nil {
		return eq
	}
	switch {
	case n.Is(ns, "r"):
		return d.readRun(n, part)
	case n.Is(ns, "fldSimple"):
		if enclosed := d.readEnclosed(n, part); enclosed != nil {
			return enclosed
		}
		return &Field{Instruction: n.Get(ns, "instr"), Kind: "simple", Inlines: d.readInlines(n, part), state: state}
	case n.Is(ns, "sdt"):
		if content := n.Child(ns, "sdtContent"); content != nil {
			return &Field{Kind: "sdt", Inlines: d.readInlines(content, part), state: state}
		}
		return &RawInline{Node: *n}
	case n.Is(ns, "commentRangeStart"):
		return &CommentRange{ID: n.Int(ns, "id"), Kind: "start", state: state}
	case n.Is(ns, "commentRangeEnd"):
		return &CommentRange{ID: n.Int(ns, "id"), Kind: "end", state: state}
	case n.Is(ns, "hyperlink"):
		return &Hyperlink{RelID: n.Get(d.words.rel, "id"), Anchor: n.Get(ns, "anchor"), Inlines: d.readInlines(n, part), state: state}
	case n.Is(ns, "ins"), n.Is(ns, "del"):
		rev := Ins{ID: n.Int(ns, "id"), Author: n.Get(ns, "author"), Date: readDate(n.Get(ns, "date")), Inlines: d.readInlines(n, part), state: state}
		if n.Is(ns, "del") {
			return (*Del)(&rev)
		}
		return &rev
	default:
		return &RawInline{Node: *n}
	}
}

func (d *Document) readRun(n *xmlx.Node, part *partState) Inline {
	ns := d.words.word
	state := nodeState{source: n, part: part}
	count := 0
	var only *xmlx.Node
	for i := range n.Children {
		child := &n.Children[i]
		if d.modeledChild(child, []string{"rPr"}) {
			count++
			only = child
		}
	}
	if count == 1 {
		switch {
		case only.Is(ns, "object"):
			if attachment := d.readAttachment(only, state); attachment != nil {
				return attachment
			}
			return &RawInline{Node: *n}
		case only.Is(ns, "ruby"):
			return d.readRuby(n, only, part)
		case only.Is(ns, "pict"), only.Is(ns, "drawing"):
			if art := d.readWordArt(only, state); art != nil {
				return art
			}
			if box := d.readTextBox(only, state); box != nil {
				return box
			}
			if only.Is(ns, "drawing") {
				if img := d.readImage(only, state); img != nil {
					return img
				}
			}
			return &RawInline{Node: *n}
		case only.Is(ns, "footnoteReference"), only.Is(ns, "endnoteReference"):
			return &FootnoteRef{ID: only.Int(ns, "id"), Endnote: only.Name.Local == "endnoteReference", state: state}
		case only.Is(ns, "commentReference"):
			return &CommentRange{ID: only.Int(ns, "id"), Kind: "reference", state: state}
		case only.Is(ns, "fldChar"):
			return &Field{Kind: only.Get(ns, "fldCharType"), state: state}
		case only.Is(ns, "instrText"), only.Is(ns, "delInstrText"):
			return &Field{Kind: "instruction", Instruction: only.Content(), state: state}
		}
	}
	props := n.Child(ns, "rPr")
	r := &Run{Props: d.readRunProps(props), state: state, format: d.readFormatChange(props.Child(ns, "rPrChange"))}
	var text strings.Builder
	for i := range n.Children {
		child := &n.Children[i]
		switch {
		case child.Is(ns, "t"), child.Is(ns, "delText"):
			text.WriteString(child.Content())
		case child.Is(ns, "tab"):
			text.WriteByte('\t')
			r.Tab = true
		case child.Is(ns, "br"), child.Is(ns, "cr"):
			if kind := child.Get(ns, "type"); kind == "page" || kind == "column" {
				if r.BreakTypes == nil {
					r.BreakTypes = map[int]string{}
				}
				r.BreakTypes[utf8.RuneCountInString(text.String())] = kind
			}
			text.WriteByte('\n')
			r.Break = true
		}
	}
	r.Text = text.String()
	return r
}

func (d *Document) readImage(n *xmlx.Node, state nodeState) *Image {
	wp, a := d.words.placement, d.words.draw
	for _, tag := range []string{"inline", "anchor"} {
		d.nextDrawing = max(d.nextDrawing, n.Child(wp, tag).Child(wp, "docPr").Int("", "id"))
	}
	container := n.Child(wp, "inline")
	wrap := "inline"
	floating := container == nil
	if floating {
		container = n.Child(wp, "anchor")
		wrap = "front"
		switch {
		case flag(container.Get("", "behindDoc")):
			wrap = "behind"
		case container.Child(wp, "wrapSquare") != nil:
			wrap = "square"
		case container.Child(wp, "wrapTight") != nil, container.Child(wp, "wrapThrough") != nil:
			wrap = "tight"
		case container.Child(wp, "wrapTopAndBottom") != nil:
			wrap = "topBottom"
		}
	}
	blip := descendant(container, a, "blip")
	id, _ := dml.BlipReference(blip, d.words.rel)
	graphic := container.Child(a, "graphic").Child(a, "graphicData")
	var diagram *smartart.Diagram
	if ref := smartart.References(graphic); ref != nil {
		diagram = smartart.Read(d.pkg, state.part.name, d.words.rel, ref)
	}
	if id == "" && diagram == nil {
		return nil
	}
	extent := container.Child(wp, "extent")
	horizontal, vertical := container.Child(wp, "positionH"), container.Child(wp, "positionV")
	xAnchor := ImageAnchor{horizontal.Get("", "relativeFrom"), strings.TrimSpace(horizontal.Child(wp, "align").Content())}
	yAnchor := ImageAnchor{vertical.Get("", "relativeFrom"), strings.TrimSpace(vertical.Child(wp, "align").Content())}
	x := textInt(horizontal.Child(wp, "posOffset"))
	y := textInt(vertical.Child(wp, "posOffset"))
	if point := container.Child(wp, "simplePos"); flag(container.Get("", "simplePos")) && point != nil {
		x, y = point.Int64("", "x"), point.Int64("", "y")
		xAnchor, yAnchor = ImageAnchor{RelativeTo: "page"}, ImageAnchor{RelativeTo: "page"}
	}
	crop := descendant(container, a, "srcRect")
	var contour []ImagePoint
	if polygon := descendant(container, wp, "wrapPolygon"); polygon != nil {
		for _, point := range polygon.Children {
			if point.Is(wp, "start") || point.Is(wp, "lineTo") {
				contour = append(contour, ImagePoint{point.Int("", "x"), point.Int("", "y")})
			}
		}
	}
	return &Image{Contour: contour, SmartArt: diagram, RelID: id, WidthEMU: extent.Int64("", "cx"), HeightEMU: extent.Int64("", "cy"), Floating: floating, Wrap: wrap,
		Crop:       [4]int{crop.Int("", "l"), crop.Int("", "t"), crop.Int("", "r"), crop.Int("", "b")},
		Border:     descendant(container, a, "ln") != nil,
		OffsetXEMU: x, OffsetYEMU: y, AnchorX: xAnchor, AnchorY: yAnchor, state: state}
}

func descendant(n *xmlx.Node, ns, name string) *xmlx.Node {
	if n == nil || n.Kind != xmlx.Element {
		return nil
	}
	if n.Is(ns, name) {
		return n
	}
	for i := range n.Children {
		if found := descendant(&n.Children[i], ns, name); found != nil {
			return found
		}
	}
	return nil
}
