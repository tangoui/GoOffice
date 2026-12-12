package layout

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"onepage-office/internal/core/ooxml/docx"
)

type Align string

const (
	AlignLeft    Align = "left"
	AlignCenter  Align = "center"
	AlignRight   Align = "right"
	AlignJustify Align = "justify"
)

type LineRule string

const (
	LineMultiple LineRule = "auto"
	LineAtLeast  LineRule = "atLeast"
	LineExact    LineRule = "exact"
)

type VerticalAlign string

const (
	Superscript VerticalAlign = "superscript"
	Subscript   VerticalAlign = "subscript"
)

type Run struct {
	Ruby, Enclosure, CombineBrackets string
	Combine                          bool
	Text                             string
	Font                             FontSpec
	SizePt                           float64
	LetterSpacing                    float64
	Vertical                         VerticalAlign
	Color, Highlight, Underline      string
	Strike, SmallCaps, Hidden        bool
	Emphasis                         string
	RevisionAuthor                   string
	RevisionKind                     string
	CommentIDs                       []int
	Object                           *InlineObject
	Equation                         *MathBox
	Attachment                       *docx.Attachment
	WordArt                          *docx.WordArt
}

type InlineObject struct {
	Width, Height float64
}

type ParaProps struct {
	NoWrap                               bool
	CharacterPitch                       float64
	Align                                Align
	LeftIndent, RightIndent, FirstIndent float64
	SpaceBefore, SpaceAfter              float64
	LineRule                             LineRule
	LineSpacing                          float64   // Factor for LineMultiple, points otherwise.
	TabStops                             []float64 // Points from the start margin, in any order.
	DefaultTab                           float64
	ListLabel                            string
	gridPitch                            float64
	containInk                           bool
}

type Para struct {
	Runs  []Run
	Props ParaProps
}

type ParaBox struct {
	Runs                []Run
	Lines               []Line
	Height              float64
	X, Y, Width         float64
	Path                []int
	Images              []ImageBox
	TOC                 bool
	Shading             string
	Borders             map[string]docx.Border
	SuppressLineNumbers bool
	DropCap             bool
}

func (b ParaBox) Bounds() Rect { return Rect{b.X, b.Y, b.Width, b.Height} }

type Line struct {
	X, Y, Width, Height float64
	Ascent, Descent     float64
	Start, End          int // Logical rune offsets within the paragraph.
	Spans               []Span
	Label               *Span
	carets              []float64
}

type Span struct {
	Typography             *Typography
	X, Width, SizePt, Rise float64
	Run                    int
	Start, End             int // Logical rune offsets within the paragraph.
	Glyphs                 []Glyph
}

type cluster struct {
	typography      *Typography
	start, end, run int
	glyphs          []Glyph
	width, used     float64
}

type runMetrics struct {
	size, rise, ascent, descent float64
}

type paragraphLayout struct {
	text      []rune
	runs      []Run
	metrics   []runMetrics
	clusters  []cluster
	breaks    []breakKind
	props     ParaProps
	label     *Span
	shapedInk bool
}

func LayoutPara(p Para, width float64, sh Shaper) ParaBox {
	return layoutPara(p, width, sh, nil)
}

// lineArea returns the horizontal interval and baseline area for a line.
type lineArea func(y, height float64) (left, right, top float64)

func layoutPara(p Para, width float64, sh Shaper, area lineArea) ParaBox {
	work := newParagraphLayout(p, sh)
	y := max(0, p.Props.SpaceBefore)
	box := ParaBox{Runs: p.Runs, Width: width}
	for start, offset := 0, 0; ; {
		left := p.Props.LeftIndent
		var label *Span
		if len(box.Lines) == 0 {
			left += p.Props.FirstIndent
			label = work.label
			if label != nil {
				end := left + label.Width
				left = p.Props.LeftIndent
				if end > left {
					left = work.tabAfter(end)
				}
			}
		}
		right := width - p.Props.RightIndent
		if area != nil {
			m := work.metrics[0]
			areaLeft, areaRight, top := area(y, work.lineHeight(m.ascent+m.descent))
			left, right, y = left+areaLeft, right-width+areaRight, top
			if label != nil {
				copy := *label
				copy.X += areaLeft
				label = &copy
			}
		}
		available := max(0, right-left)
		end, next := work.fit(start, left, available)
		line := work.makeLine(start, end, offset, left, available, next, label)
		line.Y = y
		y += line.Height
		box.Lines = append(box.Lines, line)

		if next == len(work.clusters) {
			if next > 0 && isLineSeparator(work.text[work.clusters[next-1].start]) {
				tail := work.makeLine(next, next, len(work.text), p.Props.LeftIndent, available, next, nil)
				tail.Y = y
				y += tail.Height
				box.Lines = append(box.Lines, tail)
			}
			break
		}
		start, offset = next, work.clusters[next].start
	}
	box.Height = y + max(0, p.Props.SpaceAfter)
	return box
}

func newParagraphLayout(p Para, sh Shaper) paragraphLayout {
	runeCount := 0
	for _, run := range p.Runs {
		runeCount += utf8.RuneCountInString(run.Text)
	}
	work := paragraphLayout{
		props: p.Props, runs: p.Runs, metrics: make([]runMetrics, max(1, len(p.Runs))),
		text: make([]rune, 0, runeCount), clusters: make([]cluster, 0, runeCount),
	}
	_, work.shapedInk = sh.(inkShaper)
	work.shapedInk = work.shapedInk && p.Props.containInk
	if len(p.Runs) == 0 {
		work.metrics[0] = measureRun(Run{}, sh)
	}
	for i, run := range p.Runs {
		m := measureRun(run, sh)
		work.metrics[i] = m
		start := len(work.text)
		work.text = append(work.text, []rune(run.Text)...)
		work.addRun(start, i, sh)
	}
	work.breaks = lineBreaks(work.text)
	if p.Props.ListLabel != "" {
		var font FontSpec
		if len(p.Runs) != 0 {
			font = p.Runs[0].Font
		}
		glyphs := sh.Shape([]rune(p.Props.ListLabel), font, work.metrics[0].size)
		work.label = &Span{
			X: p.Props.LeftIndent + p.Props.FirstIndent, Glyphs: glyphs,
			SizePt: work.metrics[0].size, Run: -1,
		}
		for _, glyph := range glyphs {
			work.label.Width += max(0, glyph.Advance)
		}
	}
	return work
}

func measureRun(run Run, sh Shaper) runMetrics {
	size := run.SizePt
	if size <= 0 {
		size = 11
	}
	m := runMetrics{size: size}
	switch run.Vertical {
	case Superscript:
		m.size, m.rise = size*0.65, size*0.33
	case Subscript:
		m.size, m.rise = size*0.65, -size*0.16
	}
	m.ascent, m.descent = m.size*0.8, m.size*0.2
	if sh, ok := sh.(textFontMetrics); ok {
		m.ascent, m.descent = sh.MetricsForText(run.Text, run.Font, m.size)
	} else if sh, ok := sh.(FontMetrics); ok {
		m.ascent, m.descent = sh.Metrics(run.Font, m.size)
	}
	m.ascent = max(0, m.ascent+m.rise)
	m.descent = max(0, m.descent-m.rise)
	if run.Object != nil {
		m.ascent, m.descent = run.Object.Height, 0
	}
	if run.Equation != nil {
		m.ascent, m.descent = run.Equation.Ascent, run.Equation.Descent
	}
	if run.Ruby != "" {
		m.ascent += size * .6
	}
	return m
}

func (p *paragraphLayout) addRun(start, run int, sh Shaper) {
	if object := p.runs[run].Object; object != nil && start < len(p.text) {
		p.clusters = append(p.clusters, cluster{start: start, end: len(p.text), run: run, width: object.Width})
		return
	}
	style := p.runs[run]
	if style.Hidden {
		for i := start; i < len(p.text); i++ {
			p.clusters = append(p.clusters, cluster{start: i, end: i + 1, run: run})
			p.text[i] = '\u200b'
		}
		return
	}
	if start < len(p.text) && (style.Ruby != "" || style.Enclosure != "" || style.Combine) {
		glyphs, width, typography := shapeTypography(p.text[start:], style, p.metrics[run].size, sh)
		p.clusters = append(p.clusters, cluster{start: start, end: len(p.text), run: run, glyphs: glyphs, width: width, typography: typography})
		return
	}
	for i := start; i < len(p.text); {
		r := p.text[i]
		if r == '\t' || isLineSeparator(r) {
			end := i + 1
			if r == '\r' && end < len(p.text) && p.text[end] == '\n' {
				end++
			}
			p.clusters = append(p.clusters, cluster{start: i, end: end, run: run})
			i = end
			continue
		}
		end := i + 1
		for end < len(p.text) && p.text[end] != '\t' && !isLineSeparator(p.text[end]) {
			end++
		}
		size := p.metrics[run].size
		display := p.text[i:end]
		if style.SmallCaps {
			lower := unicode.IsLower(display[0])
			j := 1
			for j < len(display) && unicode.IsLower(display[j]) == lower {
				j++
			}
			end = i + j
			display = display[:j]
			if lower {
				display = []rune(strings.ToUpper(string(display)))
				size *= .8
			}
		}
		var glyphs []Glyph
		if p.shapedInk {
			glyphs = sh.(inkShaper).ShapeInk(display, style.Font, size)
		} else {
			glyphs = sh.Shape(display, style.Font, size)
		}
		if !sort.SliceIsSorted(glyphs, func(a, b int) bool { return glyphs[a].Cluster < glyphs[b].Cluster }) {
			sort.SliceStable(glyphs, func(a, b int) bool { return glyphs[a].Cluster < glyphs[b].Cluster })
		}
		p.addClusters(glyphs, i, end, run)
		i = end
	}
}

func (p *paragraphLayout) addClusters(glyphs []Glyph, start, end, run int) {
	first := len(p.clusters)
	for i := 0; i < len(glyphs); {
		at := glyphs[i].Cluster
		next := i + 1
		for next < len(glyphs) && glyphs[next].Cluster == at {
			next++
		}
		if at >= 0 && start+at < end {
			if count := len(p.clusters); count > first {
				p.clusters[count-1].end = start + at
			} else if at > 0 {
				p.clusters = append(p.clusters, cluster{start: start, end: start + at, run: run})
			}
			var width float64
			for _, glyph := range glyphs[i:next] {
				width += max(0, glyph.Advance)
			}
			spacing := p.runs[run].LetterSpacing
			if pitch := p.props.CharacterPitch; pitch > 0 && width > 0 && !unicode.IsSpace(p.text[start+at]) {
				spacing += max(0, pitch-width)
			}
			spacing = max(-width, spacing)
			width += spacing
			glyphs[i].Advance += spacing
			p.clusters = append(p.clusters, cluster{
				start: start + at, end: end, run: run, glyphs: glyphs[i:next], width: width,
			})
		}
		i = next
	}
	if len(p.clusters) == first {
		p.clusters = append(p.clusters, cluster{start: start, end: end, run: run})
	}
}

func (p *paragraphLayout) tabAfter(x float64) float64 {
	next := math.Inf(1)
	for _, stop := range p.props.TabStops {
		if stop > x {
			next = min(next, stop)
		}
	}
	if !math.IsInf(next, 1) {
		return next
	}
	step := p.props.DefaultTab
	if step <= 0 {
		step = 36
	}
	return (math.Floor(x/step) + 1) * step
}

// fit finds visible content and the source offset for the next line. A
// whitespace separator may hang outside the measure and is omitted at wraps.
func (p *paragraphLayout) fit(start int, left, available float64) (end, next int) {
	x, lastWord, lastSafe := 0.0, start, start
	for i := start; i < len(p.clusters); i++ {
		c := &p.clusters[i]
		r := p.text[c.start]
		if isLineSeparator(r) {
			return i, i + 1
		}
		c.used = c.width
		if r == '\t' {
			c.used = p.tabAfter(left+x) - left - x
		}
		kind := p.breaks[c.end]
		if !p.props.NoWrap && x+c.used > available && i > start && !breakableSpace(r) {
			switch {
			case lastWord > start:
				return p.trim(start, lastWord), lastWord
			case lastSafe > start:
				return p.trim(start, lastSafe), lastSafe
			}
		}
		x += c.used
		if kind == forcedBreak {
			return i + 1, i + 1
		}
		if kind >= emergencyBreak {
			lastSafe = i + 1
		}
		if kind >= wordBreak {
			lastWord = i + 1
		}
	}
	return len(p.clusters), len(p.clusters)
}

func (p *paragraphLayout) trim(start, end int) int {
	for end > start && p.text[p.clusters[end-1].start] != '\t' && breakableSpace(p.text[p.clusters[end-1].start]) {
		end--
	}
	if end == start && end < len(p.clusters) {
		end++
	}
	return end
}

func (p *paragraphLayout) makeLine(start, end, offset int, left, available float64, next int, label *Span) Line {
	line := Line{X: left, Start: offset, End: offset, Label: label}
	if end > start {
		line.End = p.clusters[end-1].end
	}
	m := p.metrics[0]
	if start < end {
		m = p.metrics[p.clusters[start].run]
	}
	line.Ascent, line.Descent = m.ascent, m.descent
	gaps, glyphCount, spanCount := 0, 0, 0
	var inkAscent, inkDescent float64
	for i := start; i < end; i++ {
		c := p.clusters[i]
		m := p.metrics[c.run]
		glyphCount += max(1, len(c.glyphs))
		if i == start || p.clusters[i-1].run != c.run {
			spanCount++
		}
		line.Width += c.used
		line.Ascent, line.Descent = max(line.Ascent, m.ascent), max(line.Descent, m.descent)
		if p.props.containInk {
			a, d := p.clusterInk(c, m)
			inkAscent, inkDescent = max(inkAscent, a), max(inkDescent, d)
		}
		if i+1 < end && p.justificationGap(i) {
			gaps++
		}
	}
	line.Height = p.lineHeight(line.Ascent + line.Descent)
	if p.props.containInk {
		if label != nil {
			inkAscent, inkDescent = max(inkAscent, p.metrics[0].ascent), max(inkDescent, p.metrics[0].descent)
		}
		if inkAscent+inkDescent > 0 {
			// Keep the specified line advance when the actual ink fits.
			// The font's typographic metrics can include extra leading.
			const clearance = .25
			line.Height = max(line.Height, inkAscent+inkDescent+2*clearance)
			line.Ascent = max(inkAscent+clearance, min(line.Ascent, line.Height-inkDescent-clearance))
			line.Descent = inkDescent
		}
	}
	extra := max(0, available-line.Width)
	if p.props.NoWrap && p.props.Align != AlignJustify {
		extra = available - line.Width
	}
	gap := 0.0
	switch p.props.Align {
	case AlignCenter:
		line.X += extra / 2
	case AlignRight:
		line.X += extra
	case AlignJustify:
		if gaps > 0 && next < len(p.clusters) && !isLineSeparator(p.text[p.clusters[next-1].start]) {
			gap = extra / float64(gaps)
		}
	}
	line.carets = make([]float64, line.End-line.Start+1)
	var glyphs []Glyph
	if spanCount != 0 {
		line.Spans = make([]Span, 0, spanCount)
		glyphs = make([]Glyph, 0, glyphCount)
	}
	x := line.X
	for i := start; i < end; i++ {
		c := p.clusters[i]
		if i == start || p.clusters[i-1].run != c.run {
			m := p.metrics[c.run]
			line.Spans = append(line.Spans, Span{
				X: x, Run: c.run, Start: c.start, SizePt: m.size, Rise: m.rise, Typography: c.typography,
			})
		}
		width := c.used
		if gap != 0 && i+1 < end && p.justificationGap(i) {
			width += gap
		}
		for j := c.start; j < c.end; j++ {
			line.carets[j-offset] = x + width*float64(j-c.start)/float64(c.end-c.start)
		}
		span := &line.Spans[len(line.Spans)-1]
		at := len(glyphs)
		first := at - len(span.Glyphs)
		glyphs = append(glyphs, c.glyphs...)
		for j := at; j < len(glyphs); j++ {
			glyphs[j].Cluster = c.start
		}
		if len(c.glyphs) == 0 {
			glyphs = append(glyphs, Glyph{Rune: p.text[c.start], Cluster: c.start})
		}
		glyphs[at].Advance += width - c.width
		span.Glyphs = glyphs[first:len(glyphs):len(glyphs)]
		span.End = c.end
		x += width
		span.Width = x - span.X
	}
	line.carets[len(line.carets)-1] = x
	line.Width = x - line.X
	return line
}

func (p *paragraphLayout) clusterInk(c cluster, m runMetrics) (ascent, descent float64) {
	run := p.runs[c.run]
	switch {
	case run.Hidden, len(c.glyphs) == 0 && run.Object == nil:
		return 0, 0
	case run.Object != nil, c.typography != nil, !p.shapedInk:
		return m.ascent, m.descent
	}
	for _, glyph := range c.glyphs {
		ascent = max(ascent, glyph.InkAscent+m.rise)
		descent = max(descent, glyph.InkDescent-m.rise)
	}
	if run.Underline != "" && run.Underline != "none" || run.RevisionKind == "insert" {
		descent = max(descent, 2-m.rise)
	}
	if run.Emphasis != "" && run.Emphasis != "none" {
		if run.Emphasis == "underDot" {
			descent = max(descent, 5-m.rise)
		} else {
			ascent = max(ascent, m.size+m.rise)
		}
	}
	return ascent, descent
}

func (p *paragraphLayout) justificationGap(i int) bool {
	// The Unicode breaker permits spaces and inter-character CJK gaps. It
	// prohibits gaps that would detach opening or closing punctuation.
	c := p.clusters[i]
	return p.text[c.start] != '\t' && p.breaks[c.end] >= wordBreak
}

func (p *paragraphLayout) lineHeight(natural float64) float64 {
	spacing := p.props.LineSpacing
	switch p.props.LineRule {
	case LineExact:
		return max(0.01, spacing)
	case LineAtLeast:
		natural = max(natural, spacing)
	default:
		if spacing <= 0 {
			spacing = 1
		}
		natural *= spacing
	}
	if pitch := p.props.gridPitch; pitch > 0 {
		return math.Ceil(natural/pitch-1e-8) * pitch
	}
	return natural
}

func (b ParaBox) HitTest(x, y float64) int {
	if len(b.Lines) == 0 {
		return 0
	}
	i := sort.Search(len(b.Lines), func(i int) bool {
		return b.Lines[i].Y+b.Lines[i].Height > y
	})
	line := b.Lines[min(i, len(b.Lines)-1)]
	at := sort.Search(len(line.carets)-1, func(j int) bool {
		return x < (line.carets[j]+line.carets[j+1])/2
	})
	return line.Start + at
}

func (b ParaBox) CaretRect(offset int) Rect {
	if len(b.Lines) == 0 {
		return Rect{}
	}
	i := sort.Search(len(b.Lines), func(i int) bool { return b.Lines[i].Start > offset })
	line := b.Lines[max(0, i-1)]
	x := line.carets[min(max(0, offset-line.Start), len(line.carets)-1)]
	return Rect{X: x, Y: line.Y, W: 1, H: line.Height}
}

// Text returns the unwrapped paragraph text.
func (p Para) Text() string {
	var text strings.Builder
	for _, run := range p.Runs {
		text.WriteString(run.Text)
	}
	return text.String()
}
