package layout

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
)

type RevisionView uint8

const (
	Final RevisionView = iota
	Markup
	Original
)

type fieldContext struct {
	grid         docx.ManuscriptGrid
	page, pages  int
	headings     []Heading
	figures      []figureEntry
	indexEntries []indexEntry
	anchor       *anchorGeometry
	inCell       bool
}

func (f fieldContext) shift(x, y float64) fieldContext {
	if f.anchor != nil {
		g := *f.anchor
		g.page.X, g.page.Y = g.page.X-x, g.page.Y-y
		g.margin.X, g.margin.Y = g.margin.X-x, g.margin.Y-y
		f.anchor = &g
	}
	return f
}

type wordContext struct {
	doc     *docx.Document
	options Options
	labels  map[*docx.Paragraph]string
	notes   map[noteKey]int
}

type noteKey struct {
	id      int
	endnote bool
}

type noteMarker struct {
	noteKey
	offset int
}

type pageBreak struct {
	offset int
	kind   string
}

type paragraphMaterial struct {
	box       ParaBox
	props     docx.ParaProps
	floats    []ImageBox
	breaks    []pageBreak
	notes     []noteMarker
	textBoxes []anchoredTextBox
	toc       bool
}

type anchoredTextBox struct {
	offset int
	node   *docx.TextBox
}

func (w wordContext) paragraph(p *docx.Paragraph, width float64, sh Shaper, fields fieldContext, exclusions []ImageBox) paragraphMaterial {
	props, base := w.styles(p)
	base = w.resolveTheme(base)
	m := paragraphMaterial{props: props}
	word := Para{Props: ParaProps{
		Align: Align(props.Align), LeftIndent: pt(props.IndentLeftTwips), RightIndent: pt(props.IndentRightTwips),
		FirstIndent: pt(props.IndentFirstTwips), SpaceBefore: pt(props.SpacingBeforeTwips), SpaceAfter: pt(props.SpacingAfterTwips),
		LineRule: LineRule(props.LineRule), LineSpacing: pt(props.Line), DefaultTab: pt(w.doc.Settings.DefaultTabStopTwips),
		ListLabel: w.labels[p],
	}}
	for _, stop := range props.TabStopsTwips {
		word.Props.TabStops = append(word.Props.TabStops, pt(stop))
	}
	if props.LineRule == "" || props.LineRule == "auto" {
		word.Props.LineSpacing = float64(props.Line) / 240
	}
	word.Props.containInk = fields.inCell
	snaps := !fields.inCell
	if props.SnapToGrid != nil {
		snaps = *props.SnapToGrid
	}
	if snaps {
		if fields.grid.Type == "lines" || fields.grid.Type == "linesAndChars" {
			word.Props.gridPitch = pt(fields.grid.LinePitch)
		}
		word.Props.CharacterPitch = fields.grid.CharacterPitch(11)
	}
	switch props.Align {
	case "both", "distribute":
		word.Props.Align = AlignJustify
	case "end":
		word.Props.Align = AlignRight
	}
	inlineImages := make(map[int]ImageBox)
	offset := 0
	var comments []int
	var author, revision string
	var addText = func(s string, style docx.RunProps) {
		font := FontSpec{Family: style.FontASCII, EastAsia: style.FontEastAsia, Bold: style.Bold, Italic: style.Italic}
		if font.Family == "" {
			font.Family = w.options.DefaultFont.Family
		}
		if font.EastAsia == "" {
			font.EastAsia = w.options.DefaultFont.EastAsia
		}
		size := float64(style.SizeHalfPt) / 2
		if size <= 0 {
			size = w.options.DefaultSizePt
		}
		word.Runs = append(word.Runs, Run{
			Text: s, Font: font, SizePt: size, Vertical: VerticalAlign(style.VertAlign),
			LetterSpacing: pt(style.SpacingTwips),
			Color:         style.Color, Highlight: style.Highlight, Underline: style.Underline, Strike: style.Strike,
			SmallCaps: style.SmallCaps, Hidden: style.Hidden, Emphasis: style.Emphasis,
			RevisionAuthor: author, RevisionKind: revision, CommentIDs: slices.Clone(comments),
		})
		offset += utf8.RuneCountInString(s)
	}
	var addField = func(instruction string) bool {
		parts := fieldWords(instruction)
		if len(parts) == 0 {
			return false
		}
		switch strings.ToUpper(parts[0]) {
		case "INDEX":
			m.toc = true
			word.Props.TabStops = []float64{max(20, width-20)}
			addText(indexText(fields.indexEntries), base)
		case "PAGE":
			addText(strconv.Itoa(max(1, fields.page)), base)
		case "NUMPAGES":
			addText(strconv.Itoa(max(1, fields.pages)), base)
		case "REF":
			if len(parts) < 2 {
				return false
			}
			if text := w.doc.ReferenceText(parts[1]); text != "" {
				addText(text, base)
			} else {
				return false
			}
		case "TOC":
			m.toc = true
			word.Props.TabStops = []float64{max(20, width-20)}
			word.Props.SpaceAfter = max(word.Props.SpaceAfter, 10)
			base.SizeHalfPt = 22
			if sequence := figureSequence(parts); sequence != "" {
				addText(figureTableText(fields.figures, sequence), base)
				break
			}
			first, last := tocLevels(parts)
			var entries []string
			for _, h := range fields.headings {
				if h.Level >= first && h.Level <= last {
					entries = append(entries, h.Text+"\t"+strconv.Itoa(max(1, h.Page)))
				}
			}
			addText(strings.Join(entries, "\n"), base)
		default:
			return false
		}
		return true
	}
	var walk func([]docx.Inline)
	walk = func(inlines []docx.Inline) {
		inField, generated := false, false
		for _, value := range inlines {
			if field, ok := value.(*docx.Field); ok {
				switch field.Kind {
				case "begin":
					inField, generated = true, false
				case "end":
					inField, generated = false, false
				case "instruction":
					if inField {
						generated = addField(field.Instruction) || generated
					}
				case "separate":
				default:
					if !addField(field.Instruction) {
						walk(field.Inlines)
					}
				}
				continue
			}
			if generated {
				continue
			}
			switch v := value.(type) {
			case *docx.WordArt:
				addText("\ufffc", base)
				run := &word.Runs[len(word.Runs)-1]
				w := max(24, float64(v.WidthEMU)/12700)
				h := max(24, float64(v.HeightEMU)/12700)
				run.WordArt, run.Object = v, &InlineObject{Width: min(w, width), Height: h}
			case *docx.Attachment:
				addText("\ufffc", base)
				run := &word.Runs[len(word.Runs)-1]
				run.Attachment, run.Object = v, &InlineObject{Width: min(136, width), Height: 18}
			case *docx.Run:
				for at, kind := range v.BreakTypes {
					if kind == "page" || kind == "column" {
						m.breaks = append(m.breaks, pageBreak{offset + at, kind})
					}
				}
				style := w.runStyle(base, v.Props)
				s := v.Text
				if v.Tab && !strings.ContainsRune(s, '\t') {
					s += "\t"
				}
				if v.Break && !strings.ContainsRune(s, '\n') {
					s += "\n"
				}
				addText(s, style)
				run := &word.Runs[len(word.Runs)-1]
				run.Ruby, run.Enclosure = v.Ruby, v.Enclosure
				run.Combine, run.CombineBrackets = v.Props.Combine, v.Props.CombineBrackets
			case *docx.Image:
				box := imageBox(v, nil, width)
				if v.Floating {
					box.position(width, fields)
					m.floats = append(m.floats, box)
				} else {
					inlineImages[len(word.Runs)] = box
				}
				addText("\ufffc", base)
				object := &InlineObject{}
				if !v.Floating {
					object.Width, object.Height = box.Frame.W, box.Frame.H
				}
				word.Runs[len(word.Runs)-1].Object = object
			case *docx.Equation:
				style := base
				style.FontASCII, style.Italic = "Cambria Math", true
				addText(v.Text, style)
				r := &word.Runs[len(word.Runs)-1]
				box := LayoutEquation(v, sh, r.Font, r.SizePt)
				if len(box.Labels) > 0 {
					r.Equation, r.Object = &box, &InlineObject{Width: box.Width, Height: box.Ascent + box.Descent}
				}
			case *docx.Hyperlink:
				walk(v.Inlines)
			case *docx.TextBox:
				m.textBoxes = append(m.textBoxes, anchoredTextBox{offset, v})
				addText("\ufffc", base)
				word.Runs[len(word.Runs)-1].Object = &InlineObject{}
			case *docx.Ins:
				if w.options.Revisions != Original {
					oldAuthor, oldRevision := author, revision
					if w.options.Revisions == Markup {
						author, revision = v.Author, "insert"
					}
					walk(v.Inlines)
					author, revision = oldAuthor, oldRevision
				}
			case *docx.Del:
				if w.options.Revisions != Final {
					oldAuthor, oldRevision := author, revision
					if w.options.Revisions == Markup {
						author, revision = v.Author, "delete"
					}
					walk(v.Inlines)
					author, revision = oldAuthor, oldRevision
				}
			case *docx.CommentRange:
				if v.Kind == "start" {
					comments = append(comments, v.ID)
				} else if v.Kind == "end" {
					comments = slices.DeleteFunc(comments, func(id int) bool { return id == v.ID })
				}
			case *docx.FootnoteRef:
				key := noteKey{v.ID, v.Endnote}
				m.notes = append(m.notes, noteMarker{key, offset})
				style := base
				style.VertAlign = "superscript"
				addText(noteLabel(w.doc, w.notes[key], v.Endnote), style)
			}
		}
	}
	walk(p.Inlines)
	if len(word.Runs) == 0 {
		addText("", base)
	}
	slices.SortFunc(m.breaks, func(a, b pageBreak) int { return a.offset - b.offset })
	var area lineArea
	if len(m.floats) != 0 || len(exclusions) != 0 {
		area = floatingArea(width, append(slices.Clone(exclusions), m.floats...))
	}
	m.box = layoutPara(word, width, sh, area)
	m.box.TOC = m.toc
	m.box.Shading, m.box.Borders = props.Shading, props.Borders
	m.box.SuppressLineNumbers = props.SuppressLineNumbers
	for _, line := range m.box.Lines {
		for _, span := range line.Spans {
			if image, ok := inlineImages[span.Run]; ok {
				image.Frame.X = span.X
				image.Frame.Y = line.Y + line.Ascent - image.Frame.H
				m.box.Images = append(m.box.Images, image)
			}
		}
	}
	return m
}

func tocLevels(parts []string) (first, last int) {
	first, last = 1, 3
	for i, part := range parts[:max(0, len(parts)-1)] {
		if part == `\o` {
			a, b, ok := strings.Cut(strings.Trim(parts[i+1], "\""), "-")
			if ok {
				low, err1 := strconv.Atoi(a)
				high, err2 := strconv.Atoi(b)
				if err1 == nil && err2 == nil && low > 0 && high >= low {
					return low, high
				}
			}
		}
	}
	return
}

func pt(twips int) float64 { return float64(twips) / 20 }

func headingLevel(props docx.ParaProps) int {
	if props.OutlineSet || props.OutlineLevel > 0 && props.OutlineLevel < 9 {
		if props.OutlineLevel >= 0 && props.OutlineLevel < 9 {
			return props.OutlineLevel + 1
		}
		if props.OutlineSet {
			return 0
		}
	}
	id := strings.ReplaceAll(strings.ToLower(props.StyleID), " ", "")
	suffix, ok := strings.CutPrefix(id, "heading")
	if ok && len(suffix) == 1 && suffix[0] >= '1' && suffix[0] <= '9' {
		return int(suffix[0] - '0')
	}
	return 0
}

func noteLabel(d *docx.Document, n int, endnote bool) string {
	options := d.NoteNumbering(endnote)
	n = max(n, 1) + max(options.Start, 1) - 1
	if options.Format == "" && endnote {
		options.Format = "lowerRoman"
	}
	return formatNumber(n, options.Format)
}

func fieldWords(instruction string) []string {
	parts := strings.Fields(instruction)
	if len(parts) > 0 {
		parts[0] = strings.ToUpper(parts[0])
	}
	return parts
}
