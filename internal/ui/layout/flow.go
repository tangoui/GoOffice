package layout

import (
	"slices"
	"sort"

	"onepage-office/internal/core/ooxml/docx"
)

func (p *paginator) placeParagraph(para *docx.Paragraph, path []int, tail []docx.Block) {
	if (para.Props.DropCap == "drop" || para.Props.DropCap == "margin") && len(tail) > 0 {
		if _, ok := tail[0].(*docx.Paragraph); ok {
			p.placeDropCap(para, path)
			return
		}
	}
	x, width := p.columnGeometry()
	m := p.material(para, width, true)
	if m.props.PageBreakBefore && p.y > p.page().Margins.Top {
		p.advance("page")
		x, width = p.columnGeometry()
		m = p.material(para, width, true)
	}
	if m.props.KeepNext && p.y > p.page().Margins.Top && len(tail) > 0 {
		needed := m.box.Height + p.keepNextHeight(tail, width)
		if needed > p.room() {
			p.advance("")
			x, width = p.columnGeometry()
			m = p.material(para, width, true)
		}
	}
	// A paragraph can start as a whole on the next column if only one line
	// would fit here. Resolve that before committing its floating objects.
	if p.y > p.page().Margins.Top && widowEnabled(m.props) && len(m.box.Lines) > 1 &&
		paragraphBottom(m.box, 2) > p.room() {
		p.advance("")
		x, width = p.columnGeometry()
		m = p.material(para, width, true)
	}
	box := m.box
	box.Path = path
	for _, image := range m.floats {
		image.Frame.Y += p.y
		image.Path = path
		p.floats = append(p.floats, image)
		image.Frame.X += x
		p.page().Body = append(p.page().Body, image)
	}
	for at := 0; at < len(box.Lines); {
		limit, kind := nextManualBreak(m.breaks, box, at)
		top := 0.0
		if at > 0 {
			top = box.Lines[at].Y
		}
		room := p.room()
		end := p.fitParagraph(m, at, limit, top, room)
		if end < limit && widowEnabled(m.props) {
			switch {
			case end-at == 1 && p.y > p.page().Margins.Top && limit-at >= 2:
				end = at
			case limit-end == 1 && end-at >= 3:
				end--
			case limit-end == 1 && p.y > p.page().Margins.Top:
				end = at
			}
		}
		if end == at {
			if p.y > p.page().Margins.Top {
				p.advance("")
				x, _ = p.columnGeometry()
				continue
			}
			// An over-height line or note still consumes at least one line.
			end++
		}
		boxPart := paragraphSlice(box, at, end, top)
		boxPart.X, boxPart.Y = x, p.y
		p.page().Body = append(p.page().Body, boxPart)
		p.page().Body = append(p.page().Body, p.positionTextBoxes(boxPart, m.textBoxes)...)
		p.y += boxPart.Height
		notes := p.lineNotes(m, at, end)
		p.reserveNotes(notes)
		at = end
		if (at == limit && kind != "") || at < len(box.Lines) {
			p.advance(kind)
			x, _ = p.columnGeometry()
		}
	}
}

func (p *paginator) positionTextBoxes(para ParaBox, anchors []anchoredTextBox) []Box {
	var boxes []Box
	for _, anchor := range anchors {
		if anchor.offset < para.Lines[0].Start || anchor.offset >= para.Lines[len(para.Lines)-1].End {
			continue
		}
		node := anchor.node
		width := float64(node.WidthEMU) / emuPerPoint
		if width <= 0 {
			width = min(160, para.Width)
		}
		const inset = 4
		content, height := p.stack(node.Blocks, nil, max(1, width-2*inset), fieldText(len(p.Pages), len(p.Pages)))
		height = max(height+2*inset, float64(node.HeightEMU)/emuPerPoint)
		frame := Rect{
			X: para.X + float64(node.OffsetXEMU)/emuPerPoint,
			Y: para.Y + para.CaretRect(anchor.offset).Y + float64(node.OffsetYEMU)/emuPerPoint,
			W: width, H: height,
		}
		boxes = append(boxes, TextBoxBox{Frame: frame, Path: para.Path, Content: moveBoxes(content, inset, inset), TextBox: node})
	}
	return boxes
}

func widowEnabled(props docx.ParaProps) bool {
	return props.WidowControl == nil || *props.WidowControl
}

func (p *paginator) keepNextHeight(blocks []docx.Block, width float64) float64 {
	var height float64
	for _, b := range blocks {
		next, ok := b.(*docx.Paragraph)
		if !ok {
			break
		}
		m := p.material(next, width, false)
		if m.props.PageBreakBefore {
			break
		}
		if !m.props.KeepNext {
			lines := 1
			if widowEnabled(m.props) {
				lines = 2
			}
			return height + paragraphBottom(m.box, min(lines, len(m.box.Lines)))
		}
		height += m.box.Height
	}
	return height
}

func paragraphBottom(box ParaBox, end int) float64 {
	if end == len(box.Lines) {
		return box.Height
	}
	line := box.Lines[end-1]
	return line.Y + line.Height
}

func nextManualBreak(breaks []pageBreak, box ParaBox, first int) (int, string) {
	for _, br := range breaks {
		if br.offset < box.Lines[first].Start {
			continue
		}
		i := sort.Search(len(box.Lines)-first, func(i int) bool {
			return box.Lines[first+i].End >= br.offset
		})
		return min(len(box.Lines), first+i+1), br.kind
	}
	return len(box.Lines), ""
}

func paragraphSlice(b ParaBox, start, end int, top float64) ParaBox {
	if start == 0 && end == len(b.Lines) {
		return b
	}
	bottom := paragraphBottom(b, end)
	out := b
	out.Height = bottom - top
	out.Lines = slices.Clone(b.Lines[start:end])
	for i := range out.Lines {
		out.Lines[i].Y -= top
	}
	out.Images = nil
	for _, image := range b.Images {
		if baseline := image.Frame.Y + image.Frame.H; baseline > top && baseline <= bottom {
			image.Frame.Y -= top
			out.Images = append(out.Images, image)
		}
	}
	return out
}

type measuredNote struct {
	key    noteKey
	height float64
}

func (p *paginator) fitParagraph(m paragraphMaterial, start, limit int, top, room float64) int {
	if len(m.notes) == 0 {
		return start + sort.Search(limit-start, func(i int) bool {
			return paragraphBottom(m.box, start+i+1)-top > room+1e-8
		})
	}
	var notes []measuredNote
	var noteHeight float64
	end := start
	for end < limit {
		add := p.lineNotes(m, end, end+1)
		nextHeight := noteHeight
		for _, note := range add {
			if !slices.ContainsFunc(notes, func(n measuredNote) bool { return n.key == note.key }) {
				nextHeight += note.height
			}
		}
		if paragraphBottom(m.box, end+1)-top+nextHeight > room+1e-8 {
			break
		}
		for _, note := range add {
			if !slices.ContainsFunc(notes, func(n measuredNote) bool { return n.key == note.key }) {
				notes = append(notes, note)
			}
		}
		noteHeight = nextHeight
		end++
	}
	return end
}

func (p *paginator) lineNotes(m paragraphMaterial, start, end int) []measuredNote {
	if len(m.notes) == 0 || start == end {
		return nil
	}
	lo, hi := m.box.Lines[start].Start, m.box.Lines[end-1].End
	page := p.page()
	width := max(1, page.Size.W-page.Margins.Left-page.Margins.Right)
	var notes []measuredNote
	for _, marker := range m.notes {
		if marker.endnote || marker.offset < lo || marker.offset >= hi || slices.Contains(page.notes, marker.noteKey) ||
			slices.ContainsFunc(notes, func(n measuredNote) bool { return n.key == marker.noteKey }) {
			continue
		}
		_, h := p.noteStack(marker.noteKey, width, fieldText(len(p.Pages), len(p.Pages)))
		notes = append(notes, measuredNote{marker.noteKey, h})
	}
	return notes
}

func (p *paginator) reserveNotes(notes []measuredNote) {
	page := p.page()
	for _, note := range notes {
		if note.height > 0 {
			page.notes = append(page.notes, note.key)
			page.noteHeight += note.height
		}
	}
}

func (l *DocLayout) noteStack(key noteKey, width float64, fields fieldContext) ([]Box, float64) {
	body := l.doc.Footnotes[key.id]
	if key.endnote {
		body = l.doc.Endnotes[key.id]
	}
	if len(body) == 0 {
		return nil, 0
	}
	if first, ok := body[0].(*docx.Paragraph); ok {
		copy := *first
		run := &docx.Run{Text: noteLabel(l.doc, l.notes[key], key.endnote) + " "}
		copy.Inlines = append([]docx.Inline{run}, copy.Inlines...)
		body = slices.Clone(body)
		body[0] = &copy
	}
	return l.stack(body, nil, width, fields)
}

func (p *paginator) addEndnotes() {
	keys := make([]noteKey, 0)
	for key := range p.notes {
		if key.endnote {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b noteKey) int { return p.notes[a] - p.notes[b] })
	for _, key := range keys {
		x, width := p.columnGeometry()
		boxes, h := p.noteStack(key, width, fieldText(len(p.Pages), len(p.Pages)))
		if len(boxes) > 0 && h > p.room() && p.y > p.page().Margins.Top {
			p.advance("")
			x, width = p.columnGeometry()
			boxes, h = p.noteStack(key, width, fieldText(len(p.Pages), len(p.Pages)))
		}
		p.page().Body = append(p.page().Body, moveBoxes(boxes, x, p.y)...)
		if h > 0 {
			p.page().NoteLocations = append(p.page().NoteLocations, NoteLocation{ID: key.id, Endnote: true, Frame: Rect{X: x, Y: p.y, W: width, H: h}})
		}
		p.y += h
	}
}

func (l *DocLayout) stack(blocks []docx.Block, path []int, width float64, fields fieldContext) ([]Box, float64) {
	var boxes []Box
	var y, previousAfter float64
	for i, b := range blocks {
		var childPath []int
		if path != nil {
			childPath = pathPlus(path, i)
		}
		switch node := b.(type) {
		case *docx.Paragraph:
			key := paraKey{p: node, width: width, label: l.labels[node]}
			m, ok := l.cache[key]
			if !ok || fields.anchor != nil || fields.inCell {
				m = l.paragraph(node, width, l.sh, fields.shift(0, y), nil)
			}
			if fields.inCell {
				y -= min(previousAfter, max(0, pt(m.props.SpacingBeforeTwips)))
				previousAfter = max(0, pt(m.props.SpacingAfterTwips))
			}
			for _, image := range m.floats {
				image.Path = childPath
				image.Frame.Y += y
				boxes = append(boxes, image)
			}
			p := m.box
			p.Path, p.Y = childPath, y
			boxes = append(boxes, p)
			y += p.Height
		case *docx.Table:
			previousAfter = 0
			available := tableAvailableWidth(node, width)
			columns := tableColumns(node, available)
			x := tableOffset(node, width, columns[len(columns)-1])
			table := l.measureTable(node, childPath, available, fields.shift(x, y))
			boxes = append(boxes, table.fragment(0, table.height(), x, y, false))
			y += table.height()
		case *docx.SDT:
			previousAfter = 0
			child, h := l.stack(node.Blocks, childPath, width, fields.shift(0, y))
			boxes = append(boxes, moveBoxes(child, 0, y)...)
			y += h
		}
	}
	return boxes, y
}

func moveBoxes(boxes []Box, dx, dy float64) []Box {
	if len(boxes) == 0 {
		return nil
	}
	out := make([]Box, len(boxes))
	for i, b := range boxes {
		switch x := b.(type) {
		case ParaBox:
			x.X += dx
			x.Y += dy
			out[i] = x
		case ImageBox:
			x.Frame.X += dx
			x.Frame.Y += dy
			out[i] = x
		case TableBox:
			x.Frame.X += dx
			x.Frame.Y += dy
			out[i] = x
		case TextBoxBox:
			x.Frame.X += dx
			x.Frame.Y += dy
			out[i] = x
		}
	}
	return out
}
