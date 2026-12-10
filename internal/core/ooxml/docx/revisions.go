package docx

import (
	"context"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/xmlx"
)

type RevisionKind string

const (
	RevisionInsert RevisionKind = "ins"
	RevisionDelete RevisionKind = "del"
	RevisionFormat RevisionKind = "format"
)

type Revision struct {
	ID     int
	Kind   RevisionKind
	Author string
	Date   time.Time
	Text   string
}

type formatChange struct {
	revision Revision
	original *xmlx.Node
	previous *xmlx.Node
	props    RunProps
}

func (d *Document) readFormatChange(n *xmlx.Node) *formatChange {
	ns := d.words.word
	if n == nil {
		return nil
	}
	previous := n.Child(ns, "rPr")
	return &formatChange{revision: Revision{ID: n.Int(ns, "id"), Kind: RevisionFormat,
		Author: n.Get(ns, "author"), Date: readDate(n.Get(ns, "date"))},
		original: n, previous: previous, props: d.readRunProps(previous)}
}

// SetRevisionAuthor supplies the author for future changes.
func (d *Document) SetRevisionAuthor(author string) { d.revisionAuthor = author }

func (d *Document) RevisionAuthor() string { return d.revisionAuthor }

func (d *Document) nextChange(kind RevisionKind) Revision {
	if d.nextRevision == 0 {
		for _, r := range d.Revisions() {
			d.nextRevision = max(d.nextRevision, r.ID)
		}
	}
	d.nextRevision++
	author := d.revisionAuthor
	if author == "" {
		author = "OnePage Office"
	}
	return Revision{ID: d.nextRevision, Kind: kind, Author: author, Date: time.Now().UTC().Truncate(time.Second)}
}

// SetTrackChanges persists the Word tracking setting and applies it to
// subsequent paragraph text, insertion and run formatting edits.
func (d *Document) SetTrackChanges(on bool) {
	if d.main == nil || d.Settings.TrackChanges == on {
		return
	}
	d.Settings.TrackChanges = on
	if d.settingsPart == nil {
		d.settingsPart = d.addRelatedPart("settings", "settings", "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml")
		d.initSettingsWriter(d.settingsPart)
	}
	d.settingsPart.dirty = true
}

func (d *Document) addRelatedPart(kind, rootName, contentType string) *partState {
	dir := path.Dir(d.main.name)
	base := path.Join(dir, kind)
	name := base + ".xml"
	for i := 2; d.pkg.Part(name) != nil; i++ {
		name = base + strconv.Itoa(i) + ".xml"
	}
	xml := []byte(`<?xml version="1.0" encoding="UTF-8"?><w:` + rootName + ` xmlns:w="` + d.words.word + `"/>`)
	d.pkg.AddPart(name, contentType, xml)
	d.pkg.AddRel(d.main.name, d.words.rel+"/"+kind, path.Base(name))
	// The XML consists of a fixed element name and a known namespace URI.
	part, _ := d.readPart(context.Background(), name)
	return part
}

func (d *Document) initSettingsWriter(part *partState) {
	part.render = func() xmlx.Node {
		root := *part.root
		old := root.Child(d.words.word, "trackRevisions")
		if old != nil {
			n := *old
			value := "0"
			if d.Settings.TrackChanges {
				value = "1"
			}
			d.attr(&n, "val", value)
			replaceChild(&root, old, n)
		} else if d.Settings.TrackChanges {
			rank := []string{"writeProtection", "view", "zoom", "removePersonalInformation", "removeDateAndTime",
				"doNotDisplayPageBoundaries", "displayBackgroundShape", "printPostScriptOverText", "printFractionalCharacterWidth",
				"printFormsData", "embedTrueTypeFonts", "embedSystemFonts", "saveSubsetFonts", "saveFormsData", "mirrorMargins",
				"alignBordersAndEdges", "bordersDoNotSurroundHeader", "bordersDoNotSurroundFooter", "gutterAtTop",
				"hideSpellingErrors", "hideGrammaticalErrors", "activeWritingStyle", "proofState", "formsDesign", "attachedTemplate",
				"linkStyles", "stylePaneFormatFilter", "stylePaneSortMethod", "documentType", "mailMerge", "revisionView"}
			i := len(root.Children)
			for j, n := range root.Children {
				if n.Kind == xmlx.Element && n.Namespace() == d.words.word && !slices.Contains(rank, n.Name.Local) {
					i = j
					break
				}
			}
			root.Children = slices.Insert(slices.Clone(root.Children), i, d.node(&root, "trackRevisions"))
		}
		if lock := root.Child(d.words.word, "documentProtection"); lock != nil {
			n := *lock
			if !d.Settings.ReadOnly {
				d.attr(&n, "enforcement", "0")
			} else if !d.Settings.RestrictionPassword {
				d.attr(&n, "enforcement", "1")
			}
			replaceChild(&root, lock, n)
		} else if d.Settings.ReadOnly {
			n := d.node(&root, "documentProtection")
			d.attr(&n, "edit", "readOnly")
			d.attr(&n, "enforcement", "1")
			root.Children = append(slices.Clone(root.Children), n)
		}
		d.writeNoteNumbering(&root, "footnotePr", d.Settings.FootnoteNumbering)
		d.writeNoteNumbering(&root, "endnotePr", d.Settings.EndnoteNumbering)
		return root
	}
}

func (d *Document) trackedText(p *Paragraph, text string) {
	if text == p.Text() {
		return
	}
	var firstProps RunProps
	haveFormat := false
	var next []Inline
	insertAt := -1
	for _, inline := range p.Inlines {
		run, ok := inline.(*Run)
		if ok && run.Text != "" {
			if !haveFormat {
				firstProps, haveFormat = run.Props, true
			}
			if last, ok := lastDeletion(next); ok {
				last.Inlines = append(last.Inlines, run)
			} else {
				rev := d.nextChange(RevisionDelete)
				next = append(next, &Del{ID: rev.ID, Author: rev.Author, Date: rev.Date, Inlines: []Inline{run}, state: nodeState{dirty: true}})
			}
			if insertAt == -1 {
				insertAt = len(next)
			}
			continue
		}
		if ins, ok := inline.(*Ins); ok {
			// Existing inserted text can itself be deleted by a later review.
			if insertAt == -1 {
				insertAt = len(next) + 1
			}
			rev := d.nextChange(RevisionDelete)
			copy := *ins
			copy.Inlines = []Inline{&Del{ID: rev.ID, Author: rev.Author, Date: rev.Date, Inlines: ins.Inlines}}
			next = append(next, &copy)
			continue
		}
		next = append(next, inline)
	}
	if text != "" {
		if insertAt == -1 {
			insertAt = 0
		}
		rev := d.nextChange(RevisionInsert)
		next = slices.Insert(next, insertAt, Inline(&Ins{ID: rev.ID, Author: rev.Author, Date: rev.Date,
			Inlines: []Inline{&Run{Text: text, Props: firstProps}}}))
	}
	p.Inlines = next
	bindInlines(p.state.part, next)
	p.state.touch()
}

func lastDeletion(inlines []Inline) (*Del, bool) {
	if len(inlines) == 0 {
		return nil, false
	}
	d, ok := inlines[len(inlines)-1].(*Del)
	return d, ok && d.state.dirty
}

func walkBlockParagraphs(blocks []Block, visit func(*Paragraph)) {
	for _, block := range blocks {
		switch b := block.(type) {
		case *Paragraph:
			visit(b)
		case *Table:
			for _, row := range b.Rows {
				for _, cell := range row.Cells {
					walkBlockParagraphs(cell.Blocks, visit)
				}
			}
		case *SDT:
			walkBlockParagraphs(b.Blocks, visit)
		}
	}
}

func (d *Document) walkParagraphs(visit func(*Paragraph)) {
	walk := func(blocks []Block) { walkBlockParagraphs(blocks, visit) }
	walk(d.Body)
	for _, parts := range []map[string][]Block{d.Headers, d.Footers} {
		for _, key := range slices.Sorted(maps.Keys(parts)) {
			walk(parts[key])
		}
	}
	for _, parts := range []map[int][]Block{d.Footnotes, d.Endnotes} {
		for _, key := range slices.Sorted(maps.Keys(parts)) {
			walk(parts[key])
		}
	}
	for _, c := range d.Comments {
		walk(c.Blocks)
	}
}

func inlineChildren(n Inline) *[]Inline {
	switch item := n.(type) {
	case *Ins:
		return &item.Inlines
	case *Del:
		return &item.Inlines
	case *Hyperlink:
		return &item.Inlines
	case *Field:
		return &item.Inlines
	}
	return nil
}

func walkInlines(inlines []Inline, visit func(Inline)) {
	for _, n := range inlines {
		visit(n)
		if items := inlineChildren(n); items != nil {
			walkInlines(*items, visit)
		}
	}
}

// Revisions returns supported revisions in document order, followed by those
// in related parts.
func (d *Document) Revisions() []Revision {
	var out []Revision
	ends := map[int]bool{}
	d.walkParagraphs(func(p *Paragraph) {
		if p.EndDeletion != nil {
			ends[p.EndDeletion.ID] = true
		}
	})
	groups := map[int]int{}
	add := func(r Revision) {
		if r.Kind == RevisionDelete && ends[r.ID] {
			if i, ok := groups[r.ID]; ok {
				out[i].Text += r.Text
				return
			}
			groups[r.ID] = len(out)
		}
		out = append(out, r)
	}
	d.walkParagraphs(func(p *Paragraph) {
		walkInlines(p.Inlines, func(n Inline) {
			switch v := n.(type) {
			case *Ins:
				add(revisionOf(v, RevisionInsert))
			case *Del:
				add(revisionOf((*Ins)(v), RevisionDelete))
			case *Run:
				if v.format != nil {
					r := v.format.revision
					r.Text = v.Text
					out = append(out, r)
				}
			}
		})
		if p.EndDeletion != nil {
			r := *p.EndDeletion
			r.Text = "\n"
			add(r)
		}
	})
	return out
}

func revisionOf(n *Ins, kind RevisionKind) Revision {
	var text strings.Builder
	appendText(&text, n.Inlines)
	return Revision{ID: n.ID, Kind: kind, Author: n.Author, Date: n.Date, Text: text.String()}
}

func (d *Document) Accept(id int) { d.resolveChanges(id, false, true) }
func (d *Document) Reject(id int) { d.resolveChanges(id, false, false) }
func (d *Document) AcceptAll()    { d.resolveChanges(0, true, true) }
func (d *Document) RejectAll()    { d.resolveChanges(0, true, false) }

func (d *Document) resolveChanges(id int, all, accept bool) {
	d.walkParagraphs(func(p *Paragraph) {
		if next, changed := d.resolveInlines(p.Inlines, id, all, accept); changed {
			p.Inlines = next
			p.state.touch()
		}
	})
	for i := 0; i < len(d.Body); i++ {
		p, ok := d.Body[i].(*Paragraph)
		if !ok {
			continue
		}
		for p.EndDeletion != nil && (all || p.EndDeletion.ID == id) {
			p.EndDeletion = nil
			p.state.touch()
			if !accept || i+1 >= len(d.Body) {
				break
			}
			q, ok := d.Body[i+1].(*Paragraph)
			if !ok {
				break
			}
			p.Inlines = append(slices.Clone(p.Inlines), q.Inlines...)
			p.EndDeletion = q.EndDeletion
			d.ReplaceBlocks(i+1, i+2, nil)
		}
	}
}

func (d *Document) resolveInlines(inlines []Inline, id int, all, accept bool) ([]Inline, bool) {
	out := make([]Inline, 0, len(inlines))
	changed := false
	for _, inline := range inlines {
		var wrap *Ins
		insertion := false
		switch v := inline.(type) {
		case *Ins:
			wrap, insertion = v, true
		case *Del:
			wrap = (*Ins)(v)
		case *Run:
			if change := v.format; change != nil && (all || change.revision.ID == id) {
				if !accept {
					v.Props = change.props
					v.restoreFormat = change
				}
				v.format = nil
				v.formatDirty = true
				v.state.touch()
				changed = true
			}
		}
		if wrap != nil && (all || wrap.ID == id) {
			changed = true
			if insertion == accept {
				children, _ := d.resolveInlines(wrap.Inlines, id, all, accept)
				out = append(out, d.promoteInlines(wrap.state.source, children)...)
			}
			continue
		}
		if items := inlineChildren(inline); items != nil {
			if next, edited := d.resolveInlines(*items, id, all, accept); edited {
				*items = next
				changed = true
			}
		}
		out = append(out, inline)
	}
	return out, changed
}

// promoteInlines carries namespace declarations formerly provided by a
// removed revision wrapper.
func (d *Document) promoteInlines(wrapper *xmlx.Node, children []Inline) []Inline {
	if wrapper == nil {
		return children
	}
	for _, child := range children {
		var source **xmlx.Node
		switch n := child.(type) {
		case *Run:
			source = &n.state.source
		case *Field:
			source = &n.state.source
		case *Ins:
			source = &n.state.source
		case *Del:
			source = &n.state.source
		case *Hyperlink:
			source = &n.state.source
		case *Image:
			source = &n.state.source
		case *FootnoteRef:
			source = &n.state.source
		case *CommentRange:
			source = &n.state.source
		case *RawInline:
			n.Node.InheritNamespaces(wrapper)
		}
		if source != nil && *source != nil {
			copy := **source
			copy.InheritNamespaces(wrapper)
			*source = &copy
		}
	}
	return children
}

func renameDeletionText(children []xmlx.Node, ns string, deleted bool) []xmlx.Node {
	from, to := "delText", "t"
	fromInstr, toInstr := "delInstrText", "instrText"
	if deleted {
		from, to = to, from
		fromInstr, toInstr = toInstr, fromInstr
	}
	copied := false
	for i := range children {
		switch {
		case children[i].Is(ns, from):
			if !copied {
				children = slices.Clone(children)
				copied = true
			}
			children[i].Name.Local = to
		case children[i].Is(ns, fromInstr):
			if !copied {
				children = slices.Clone(children)
				copied = true
			}
			children[i].Name.Local = toInstr
		}
	}
	return children
}

func (d *Document) writeFormatChange(parent, current, original *xmlx.Node, r *Run) xmlx.Node {
	if restore := r.restoreFormat; restore != nil && restore.previous != nil && r.format == nil {
		out := *restore.previous
		if restore.original != nil {
			out.InheritNamespaces(restore.original)
		}
		return d.writeRunProps(parent, &out, restore.props, r.Props)
	}
	out := *current
	ns := d.words.word
	out.Children = slices.DeleteFunc(slices.Clone(current.Children), func(n xmlx.Node) bool { return n.Is(ns, "rPrChange") })
	if r.format == nil {
		return out
	}
	change := r.format
	before := d.readRunProps(original)
	previous := d.writeRunProps(&out, original, before, change.props)
	previous.Children = slices.DeleteFunc(slices.Clone(previous.Children), func(n xmlx.Node) bool { return n.Is(ns, "rPrChange") })
	n := d.node(&out, "rPrChange")
	d.attr(&n, "id", strconv.Itoa(change.revision.ID))
	d.attr(&n, "author", change.revision.Author)
	d.attr(&n, "date", change.revision.Date.Format(time.RFC3339))
	n.Children = append(n.Children, previous)
	out.Children = append(out.Children, n)
	return out
}

func (d *Document) SetReadOnly(readOnly bool) bool {
	if d.Settings.ReadOnly == readOnly || !readOnly && d.Settings.RestrictionPassword {
		return false
	}
	if d.settingsPart == nil {
		d.settingsPart = d.addRelatedPart("settings", "settings", "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml")
		d.initSettingsWriter(d.settingsPart)
	}
	d.Settings.ReadOnly = readOnly
	d.settingsPart.dirty = true
	return true
}
