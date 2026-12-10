// Package docx models a subset of WordprocessingML and preserves the source
// XML of unmapped content for round-trip editing.
package docx

import (
	"encoding/xml"
	"slices"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
)

// Document and its nodes must be used from one goroutine at a time.
// Independently opened documents can be used concurrently. Use the editing
// methods to persist changes. Public fields can also initialize new nodes.
type Document struct {
	PageBackground      string
	Body                []Block
	Sections            []Section
	Styles              *Styles
	Numbering           *Numbering
	Headers, Footers    map[string][]Block // Keyed by the main part's relationship ID.
	Footnotes, Endnotes map[int][]Block
	Comments            []Comment
	Settings            Settings

	settingsPart, commentsPart *partState
	changedStyles              map[string]bool
	threadDirty                bool
	nextRevision               int
	revisionAuthor             string
	pkg                        *opc.Package
	main                       *partState
	parts                      []*partState
	nextImage                  int
	nextDrawing                int
	smartArtTheme              *dml.Theme
	smartArtThemeLoaded        bool
	words                      namespaces
}

type namespaces struct{ word, rel, draw, placement string }

type partState struct {
	doc    *Document
	name   string
	root   *xmlx.Node
	dirty  bool
	render func() xmlx.Node
}

type nodeState struct {
	source *xmlx.Node
	part   *partState
	dirty  bool
}

func (s *nodeState) touch() {
	s.dirty = true
	if s.part != nil {
		s.part.dirty = true
	}
}

type Block interface{ isBlock() }

type Paragraph struct {
	Props       ParaProps
	Inlines     []Inline
	EndDeletion *Revision
	// Raw lists unknown children in original order. Their positions are also
	// reflected by RawInline entries in Inlines.
	Raw   []xmlx.Node
	state nodeState
}

type Align string
type LineRule string

type ParaProps struct {
	StyleID                                             string
	Align                                               Align
	IndentLeftTwips, IndentRightTwips, IndentFirstTwips int
	SpacingBeforeTwips, SpacingAfterTwips               int
	SpacingBeforeSet, SpacingAfterSet                   bool
	LineRule                                            LineRule
	Line                                                int // Twips, or 240ths of a line when LineRule is auto.
	NumID, NumLevel                                     int
	KeepNext, PageBreakBefore                           bool
	OutlineLevel                                        int
	OutlineSet                                          bool
	WidowControl                                        *bool
	SnapToGrid                                          *bool
	TabStopsTwips                                       []int
	Shading                                             string
	SuppressLineNumbers                                 bool
	DropCap                                             string
	DropCapLines                                        int
	Borders                                             map[string]Border
	Raw                                                 []xml.Attr
}

type Inline interface{ isInline() }

type Run struct {
	Ruby, Enclosure       string
	Props                 RunProps
	Text                  string
	Tab, Break            bool
	BreakTypes            map[int]string // Non-default breaks keyed by rune offset in Text.
	state                 nodeState
	textDirty             bool
	format, restoreFormat *formatChange
	formatDirty           bool
}

type RunProps struct {
	Combine                                    bool
	CombineBrackets                            string
	StyleID, FontASCII, FontEastAsia           string
	FontASCIITheme, FontEastAsiaTheme          string
	Language                                   string
	ColorTheme                                 string
	SizeHalfPt                                 int
	SpacingTwips                               int
	Bold, Italic, Strike                       bool
	BoldOff, ItalicOff, StrikeOff              bool
	SmallCaps, Hidden, SmallCapsOff, HiddenOff bool
	Emphasis                                   string
	Underline, Color, Highlight, VertAlign     string
}

type ImagePoint struct{ X, Y int }

type Image struct {
	Contour                []ImagePoint
	SmartArt               *smartart.Diagram // Shares the placement and wrapping of a picture.
	RelID                  string
	Crop                   [4]int // Left, top, right, bottom in 1/1000 percent.
	WidthEMU, HeightEMU    int64
	Floating               bool
	Border                 bool
	Wrap                   string // inline, square, tight, topBottom, behind or front
	OffsetXEMU, OffsetYEMU int64
	AnchorX, AnchorY       ImageAnchor
	drawingID              int
	state                  nodeState
}

type ImageAnchor struct {
	RelativeTo, Align string
}

type TextBox struct {
	Geometry               string
	Blocks                 []Block
	WidthEMU, HeightEMU    int64
	OffsetXEMU, OffsetYEMU int64
	Vertical               bool
	state                  nodeState
}

type Field struct {
	Instruction string
	Kind        string // simple, begin, separate, end, instruction or sdt
	Inlines     []Inline
	state       nodeState
}

type FootnoteRef struct {
	ID      int
	Endnote bool
	state   nodeState
}

type CommentRange struct {
	ID    int
	Kind  string // start, end or reference
	state nodeState
}

type Ins struct {
	ID      int
	Author  string
	Date    time.Time
	Inlines []Inline
	state   nodeState
}

type Del Ins

type Hyperlink struct {
	RelID, Anchor string
	Inlines       []Inline
	state         nodeState
}

type RawInline struct{ Node xmlx.Node }
type RawBlock struct{ Node xmlx.Node }

type SDT struct {
	Alias, Tag, Gallery string
	Blocks              []Block
	state               nodeState
}

type Table struct {
	Props TableProps
	Grid  []int // Twips
	Rows  []Row
	state nodeState
}

type TableProps struct {
	Align              Align
	StyleID            string
	Width, IndentTwips int
	WidthType          string // dxa (twips), pct (50ths of a percent) or auto
	Borders            map[string]Border
	CellMargins        map[string]int // Twips, keyed by edge.
}

type Border struct {
	Style, Color          string
	SizeEighthPt, SpacePt int
}

type Row struct {
	Cells       []TableCell
	Header      bool
	CantSplit   bool
	HeightTwips int
	HeightRule  string // auto, atLeast or exact
	state       nodeState
}

type TableCell struct {
	GridSpan int
	VMerge   string
	Blocks   []Block
	Shading  string
	VAlign   string
	Borders  map[string]Border
	Margins  map[string]int // Twips, keyed by edge.
	state    nodeState
}

type Section struct {
	LineNumbering            LineNumbering
	TextDirection            string
	Grid                     ManuscriptGrid
	PageBorder               Border
	PageWTwips, PageHTwips   int
	Landscape                bool
	Margins                  [4]int            // Top, right, bottom, left in twips.
	HeaderRefs, FooterRefs   map[string]string // Keyed by default, first or even.
	Cols                     int
	ColumnGapTwips           int
	TitlePg                  bool
	EndBlock                 int // Exclusive body index. Zero denotes the final section.
	BreakType                string
	HeaderTwips, FooterTwips int
}

type LineNumbering struct {
	CountBy, Start, DistanceTwips int
	Restart                       string
}

type Styles struct {
	ByID             map[string]Style
	DefaultParagraph string
	DefaultTable     string
	Paragraph        ParaProps
	Run              RunProps
}

type Style struct {
	ID, Name, Kind, BasedOn, Next string
	Paragraph                     ParaProps
	Run                           RunProps
	TableBorders                  map[string]Border
	CellMargins                   map[string]int
}

type Numbering struct {
	Instances map[int]int
	Abstracts map[int]map[int]NumberLevel
	Overrides map[int]map[int]NumberLevel
}

type NumberLevel struct {
	Start        int
	Format, Text string
	Paragraph    ParaProps
}

func (n *Numbering) Level(numID, level int) NumberLevel {
	if n == nil {
		return NumberLevel{}
	}
	if override, ok := n.Overrides[numID][level]; ok {
		return override
	}
	return n.Abstracts[n.Instances[numID]][level]
}

type Settings struct {
	FootnoteNumbering, EndnoteNumbering NoteNumbering
	ReadOnly, RestrictionPassword       bool
	TrackChanges                        bool
	DefaultTabStopTwips                 int
	EvenAndOddHeaders                   bool
}

type NoteNumbering struct {
	Format string
	Start  int
}

type Comment struct {
	Reply, Resolved bool
	ParentID        int
	paragraphID     string
	Anchor          RangeRef
	Anchored        bool
	ID              int
	Author, Text    string
	Date            time.Time
	Blocks          []Block
}

func (*Paragraph) isBlock() {}
func (*Table) isBlock()     {}
func (*SDT) isBlock()       {}
func (*RawBlock) isBlock()  {}

func (*Run) isInline()          {}
func (*Image) isInline()        {}
func (*TextBox) isInline()      {}
func (*Field) isInline()        {}
func (*FootnoteRef) isInline()  {}
func (*CommentRange) isInline() {}
func (*Ins) isInline()          {}
func (*Del) isInline()          {}
func (*Hyperlink) isInline()    {}
func (*RawInline) isInline()    {}

// Text returns the paragraph's visible text, including inserted text and field
// results. Deleted text and field instructions are omitted.
func (p *Paragraph) Text() string {
	var text strings.Builder
	appendText(&text, p.Inlines)
	return text.String()
}

func appendText(text *strings.Builder, inlines []Inline) {
	for _, inline := range inlines {
		switch v := inline.(type) {
		case *Run:
			text.WriteString(v.Text)
			if v.Tab && !strings.Contains(v.Text, "\t") {
				text.WriteByte('\t')
			}
			if v.Break && !strings.Contains(v.Text, "\n") {
				text.WriteByte('\n')
			}
		case *Equation:
			text.WriteString(v.Text)
		case *Ins:
			appendText(text, v.Inlines)
		case *Hyperlink:
			appendText(text, v.Inlines)
		case *Field:
			appendText(text, v.Inlines)
		}
	}
}

// SetText replaces plain text while keeping the first run's formatting and
// preserving non-text inline elements.
func (p *Paragraph) SetText(text string) {
	if part := p.state.part; part != nil && part.doc.Settings.TrackChanges {
		part.doc.trackedText(p, text)
		return
	}
	first := true
	for _, inline := range p.Inlines {
		run, ok := inline.(*Run)
		if !ok || (run.Text == "" && (run.Tab || run.Break)) {
			continue
		}
		value := ""
		if first {
			value = text
			first = false
		}
		run.setText(value)
	}
	if first && text != "" {
		run := &Run{Text: text, state: nodeState{part: p.state.part}}
		p.Inlines = append([]Inline{run}, p.Inlines...)
	}
	p.state.touch()
}

func (r *Run) setText(text string) {
	if text != r.Text {
		r.Text = text
		r.textDirty = true
		r.state.touch()
	}
}

// SetProps changes a run's formatting and marks the containing part dirty.
func (r *Run) SetProps(props RunProps) {
	if r.Props != props {
		if part := r.state.part; part != nil && part.doc.Settings.TrackChanges && r.format == nil {
			r.format = &formatChange{revision: part.doc.nextChange(RevisionFormat), props: r.Props}
			r.formatDirty = true
		}
		r.Props = props
		r.state.touch()
	}
}

// InsertParagraph inserts at a body index. An out-of-range index is clamped.
func (d *Document) InsertParagraph(at int, p *Paragraph) {
	if p == nil {
		return
	}
	if d.Settings.TrackChanges && len(p.Inlines) > 0 && p.state.source == nil {
		rev := d.nextChange(RevisionInsert)
		p.Inlines = []Inline{&Ins{ID: rev.ID, Author: rev.Author, Date: rev.Date, Inlines: p.Inlines}}
	}
	bindBlocks(d.main, []Block{p})
	d.Body = slices.Insert(d.Body, min(max(at, 0), len(d.Body)), Block(p))
	d.main.dirty = true
}

// DeleteBlock deletes the block at a body index if it exists.
func (d *Document) DeleteBlock(at int) {
	if at >= 0 && at < len(d.Body) {
		d.Body = slices.Delete(d.Body, at, at+1)
		d.main.dirty = true
	}
}

func bindBlocks(part *partState, blocks []Block) {
	for _, b := range blocks {
		switch b := b.(type) {
		case *Paragraph:
			b.state.part = part
			bindInlines(part, b.Inlines)
		case *SDT:
			b.state.part = part
			bindBlocks(part, b.Blocks)
		case *Table:
			b.state.part = part
			for i := range b.Rows {
				row := &b.Rows[i]
				row.state.part = part
				for j := range row.Cells {
					cell := &row.Cells[j]
					cell.state.part = part
					bindBlocks(part, cell.Blocks)
				}
			}
		}
	}
}

func bindInlines(part *partState, inlines []Inline) {
	for _, item := range inlines {
		switch n := item.(type) {
		case *Run:
			n.state.part = part
		case *Image:
			n.state.part = part
		case *Ins:
			n.state.part = part
			bindInlines(part, n.Inlines)
		case *Del:
			n.state.part = part
			bindInlines(part, n.Inlines)
		case *Field:
			n.state.part = part
			bindInlines(part, n.Inlines)
		case *Hyperlink:
			n.state.part = part
			bindInlines(part, n.Inlines)
		case *TextBox:
			n.state.part = part
			bindBlocks(part, n.Blocks)
		}
	}
}
