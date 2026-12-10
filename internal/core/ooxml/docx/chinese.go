package docx

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

type ManuscriptGrid struct {
	Type                 string
	LinePitch, CharSpace int // Twips per row, then character pitch above 11pt in 4096ths of a point.
}

func NewManuscriptGrid(section Section, mode string, rows, columns int) (ManuscriptGrid, error) {
	if mode == "" {
		return ManuscriptGrid{}, nil
	}
	height := section.PageHTwips - section.Margins[0] - section.Margins[2]
	width := section.PageWTwips - section.Margins[1] - section.Margins[3]
	if (mode != "lines" && mode != "linesAndChars") || rows < 5 || rows > 100 ||
		columns < 5 || columns > 100 || height <= 0 || width <= 0 {
		return ManuscriptGrid{}, fmt.Errorf("invalid manuscript grid")
	}
	grid := ManuscriptGrid{Type: mode, LinePitch: height / rows}
	if mode == "linesAndChars" {
		grid.CharSpace = int(math.Floor((float64(width)/float64(columns)/20 - 11) * 4096))
	}
	return grid, nil
}

func (g ManuscriptGrid) CharacterPitch(defaultPt float64) float64 {
	if g.Type != "linesAndChars" && g.Type != "snapToChars" {
		return 0
	}
	return max(1, defaultPt+float64(g.CharSpace)/4096)
}

func (d *Document) writeManuscriptGrid(section *xmlx.Node, grid ManuscriptGrid) {
	ns := d.words.word
	old := section.Child(ns, "docGrid")
	if grid == (ManuscriptGrid{}) {
		section.Children = slices.DeleteFunc(slices.Clone(section.Children), func(n xmlx.Node) bool { return n.Is(ns, "docGrid") })
		return
	}
	item := originalOr(old, d.node(section, "docGrid"))
	if grid.Type != "" {
		d.attr(&item, "type", grid.Type)
	}
	d.attr(&item, "linePitch", strconv.Itoa(grid.LinePitch))
	d.attr(&item, "charSpace", strconv.Itoa(grid.CharSpace))
	if old == nil {
		at := len(section.Children)
		for i := range section.Children {
			if section.Children[i].Is(ns, "printerSettings") || section.Children[i].Is(ns, "sectPrChange") {
				at = i
				break
			}
		}
		section.Children = slices.Insert(slices.Clone(section.Children), at, item)
	} else {
		replaceChild(section, old, item)
	}
}

func (d *Document) readRuby(outer, ruby *xmlx.Node, part *partState) *Run {
	ns := d.words.word
	base := ruby.Child(ns, "rubyBase")
	out := &Run{state: nodeState{source: outer, part: part}}
	for _, side := range []struct {
		node *xmlx.Node
		text *string
	}{
		{base, &out.Text}, {ruby.Child(ns, "rt"), &out.Ruby},
	} {
		var text strings.Builder
		for _, n := range side.node.Elements(ns, "r") {
			for _, t := range n.Elements(ns, "t") {
				text.WriteString(t.Content())
			}
		}
		*side.text = text.String()
	}
	out.Props = d.readRunProps(base.Child(ns, "r").Child(ns, "rPr"))
	return out
}

func (d *Document) readEnclosed(field *xmlx.Node, part *partState) *Run {
	ns := d.words.word
	instruction := strings.TrimSpace(field.Get(ns, "instr"))
	const prefix = "EQ \\o\\ac("
	if !strings.HasPrefix(strings.ToLower(instruction), strings.ToLower(prefix)) || !strings.HasSuffix(instruction, ")") {
		return nil
	}
	mark, text, ok := strings.Cut(instruction[len(prefix):len(instruction)-1], ",")
	mark, text = strings.TrimSpace(mark), strings.TrimSpace(text)
	if !ok || !strings.Contains("○□△◇", mark) || len([]rune(mark)) != 1 || text == "" {
		return nil
	}
	inner := field.Child(ns, "r")
	return &Run{Text: text, Enclosure: mark, Props: d.readRunProps(inner.Child(ns, "rPr")),
		state: nodeState{source: field, part: part}}
}

func (d *Document) writeChineseRun(parent *xmlx.Node, run *Run, deleted bool) xmlx.Node {
	if run.state.source != nil && !run.state.dirty && !run.textDirty && !deleted {
		return *run.state.source
	}
	base := *run
	base.state.source, base.Ruby, base.Enclosure = nil, "", ""
	if run.Ruby == "" {
		field := d.node(parent, "fldSimple")
		d.attr(&field, "instr", " EQ \\o\\ac("+run.Enclosure+","+run.Text+") ")
		field.Children = []xmlx.Node{d.writeRun(&field, &base, deleted)}
		return field
	}
	outer := d.node(parent, "r")
	ruby := d.node(&outer, "ruby")
	props := d.node(&ruby, "rubyPr")
	font := max(1, run.Props.SizeHalfPt)
	if font == 1 {
		font = 22
	}
	props.Children = []xmlx.Node{
		d.val(&props, "rubyAlign", "center"), d.val(&props, "hps", strconv.Itoa(font/2)),
		d.val(&props, "hpsRaise", strconv.Itoa(font/2)), d.val(&props, "hpsBaseText", strconv.Itoa(font)),
		d.val(&props, "lid", "zh-CN"),
	}
	rt := d.node(&ruby, "rt")
	rt.Children = []xmlx.Node{d.writeRun(&rt, &Run{Text: run.Ruby, Props: RunProps{SizeHalfPt: font / 2}}, false)}
	body := d.node(&ruby, "rubyBase")
	body.Children = []xmlx.Node{d.writeRun(&body, &base, deleted)}
	ruby.Children = []xmlx.Node{props, rt, body}
	outer.Children = []xmlx.Node{ruby}
	return outer
}
