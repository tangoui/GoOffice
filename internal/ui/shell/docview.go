package shell

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/docview"
	"gooffice/internal/ui/layout"
	"gooffice/internal/ui/widget"
)

type wordViewMode uint8

const (
	wordPage wordViewMode = iota
	wordOutline
	wordReading
	wordWeb
)

type wordPageSettings struct {
	open               bool
	tab                int
	paper, orientation string
	width, height      string
	margins            [4]string
	header, footer     string
	firstPage          bool
}

var wordViewCommands = map[string]string{
	"d:view:page": "页面视图", "d:view:outline": "大纲", "d:view:read": "阅读模式", "d:view:web": "Web 版式",
	"d:pagesetup": "页面设置…",
}

func (s *Shell) registerWordViews(add func(command.Command)) {
	for _, key := range sortedWordKeys(wordViewCommands) {
		add(command.Command{ID: key, Label: wordViewCommands[key], Enabled: s.wordReady, Checked: func() bool {
			v := s.activeDocument()
			return v != nil && key != "d:pagesetup" && v.mode == wordViewFor(key)
		}, Run: func(string) {
			if v := s.activeDocument(); v != nil && v.editor != nil {
				if key == "d:pagesetup" {
					s.openWordPageSettings(v, 0)
				} else {
					s.setWordView(v, wordViewFor(key))
				}
			}
		}})
	}
}

func wordViewFor(key string) wordViewMode {
	switch key {
	case "d:view:outline":
		return wordOutline
	case "d:view:read":
		return wordReading
	case "d:view:web":
		return wordWeb
	default:
		return wordPage
	}
}

func (s *Shell) setWordView(v *wordDocument, mode wordViewMode) {
	if v.mode == mode {
		return
	}
	v.mode = mode
	v.scrollY, v.scrollX = 0, 0
	v.jump = false
	if mode != wordWeb {
		v.editor.SetWebWidth(0)
	}
}

func (s *Shell) drawWordReading(c *ui.Context, v *wordDocument) {
	p := s.palette()
	bg := color.NRGBA{R: 244, G: 239, B: 227, A: 255}
	ui.StackBox(c, func() {
		ui.Scroll(c, func() {
			for start := 0; start < len(v.editor.Layout.Pages); start += 2 {
				ui.Key(c, start, func() {
					ui.Row(c, func() {
						for i := start; i < min(start+2, len(v.editor.Layout.Pages)); i++ {
							page := v.editor.Layout.Pages[i]
							width := min(560, c.Size().W*.44)
							scale := width / float32(page.Size.W)
							box := ui.Div(c, uilayout.Size(width, float32(page.Size.H)*scale), uilayout.Shrink(0)).Bg(p.Paper).Shadow(paperShadow())
							box.Paint(func(l *paint.List, r geom.Rect) {
								painter := wordPainter{list: l, view: v, ink: p.PaperInk, scale: scale, printing: true}
								painter.boxes(page.Header, r.X, r.Y)
								painter.boxes(page.Body, r.X, r.Y)
								painter.boxes(page.Footnotes, r.X, r.Y)
								painter.boxes(page.Footer, r.X, r.Y)
							})
						}
					}, uilayout.Gap(28), uilayout.Center(), uilayout.Shrink(0))
				})
			}
		}, uilayout.Fill(), uilayout.Padding(geom.Insets{Top: 34, Bottom: 52, Left: 16, Right: 16}), uilayout.Gap(28)).Bg(bg)
		ui.Row(c, func() {
			if ui.Button(c, "阅读模式 · Esc 退出").Text().Clicked() {
				s.setWordView(v, wordPage)
				c.Invalidate()
			}
		}, uilayout.Abs(uilayout.Unset, uilayout.Unset, 14, 12)).Bg(bg).Radius(6)
	}, uilayout.Fill())
}

func (s *Shell) drawWordOutlineMode(c *ui.Context, v *wordDocument) {
	p := s.palette()
	e := v.editor
	if v.folded == nil {
		v.folded = map[string]bool{}
	}
	minimal := func(h layout.Heading) string { return fmt.Sprint(h.Path) }
	ui.Column(c, func() {
		ui.Row(c, func() {
			for _, action := range []struct {
				title string
				delta int
			}{{"提升级别", -1}, {"降低级别", 1}} {
				if ui.Button(c, action.title).Size(ui.Small).Clicked() {
					level := 1
					found := false
					for _, h := range e.Layout.Headings {
						if slices.Equal(h.Path, e.Selection.Focus.Path) {
							level = h.Level
							found = true
							break
						}
					}
					if !found && len(e.Layout.Headings) > 0 {
						h := e.Layout.Headings[0]
						e.SetCaret(docview.Pos{Path: h.Path}, false)
						level = h.Level
					}
					e.ApplyStyle("Heading" + strconv.Itoa(min(9, max(1, level+action.delta))))
					s.wordChanged(v)
					c.Invalidate()
				}
			}
			if ui.Button(c, "展开全部").Size(ui.Small).Clicked() {
				clear(v.folded)
				c.Invalidate()
			}
			if ui.Button(c, "折叠全部").Size(ui.Small).Clicked() {
				for _, h := range e.Layout.Headings {
					v.folded[minimal(h)] = true
				}
				c.Invalidate()
			}
		}, uilayout.Pad(8), uilayout.Gap(6), uilayout.Self(uilayout.AlignCenter)).Bg(p.Panel).Radius(6)
		ui.Scroll(c, func() {
			if len(e.Document.Body) > 0 {
				if title, ok := e.Document.Body[0].(*docx.Paragraph); ok && title.Props.StyleID == "Title" {
					ui.Row(c, func() { label(c, title.Text(), 22, p.PaperInk).FontFamily(docEastAsiaFonts).Strong() }, uilayout.Center(), uilayout.PadVH(8, 0))
				}
			}
			hiddenUnder := 0
			for _, h := range e.Layout.Headings {
				if hiddenUnder != 0 && h.Level > hiddenUnder {
					continue
				}
				hiddenUnder = 0
				key := minimal(h)
				if v.folded[key] {
					hiddenUnder = h.Level
				}
				ui.Key(c, key, func() {
					ui.Row(c, func() {
						fold := "⊖"
						if v.folded[key] {
							fold = "⊕"
						}
						if ui.Button(c, fold).Text().A11yLabel("折叠或展开 " + h.Text).Clicked() {
							v.folded[key] = !v.folded[key]
							c.Invalidate()
						}
						box := ui.Row(c, func() { label(c, h.Text, 17, p.PaperInk).FontFamily(docEastAsiaFonts).Strong() }, uilayout.Grow(1), uilayout.Middle())
						if buttonHit(c, box, h.Text, false, p.Hover).Clicked {
							e.SetCaret(docview.Pos{Path: h.Path}, false)
							c.Invalidate()
						}
					}, uilayout.Gap(10), uilayout.PadSE(0, float32(20*h.Level), 8), uilayout.Middle(), uilayout.H(34))
				})
			}
		}, uilayout.Grow(1), uilayout.W(min(640, c.Size().W*.62)), uilayout.Self(uilayout.AlignCenter), uilayout.Pad(20))
	}, uilayout.Grow(1), uilayout.MinH(0), uilayout.Pad(12)).Bg(p.Desk)
}

var wordPapers = []struct {
	name string
	w, h float64
}{
	{"A4", 21, 29.7}, {"A3", 29.7, 42}, {"A5", 14.8, 21}, {"B5", 17.6, 25}, {"16 开", 18.4, 26}, {"Letter", 21.59, 27.94},
}

const twipsPerCM = 1440.0 / 2.54

func wordCentimeters(twips int) string {
	return strconv.FormatFloat(float64(twips)/twipsPerCM, 'f', 2, 64)
}

func wordTwips(cm string) int { return int(math.Round(twipsPerCM * parseWordNumber(cm))) }

func (s *Shell) changeWordPage(v *wordDocument, apply func(*docx.Section)) {
	v.editor.EditSections(func(sections []docx.Section) []docx.Section {
		apply(&sections[v.editor.SectionIndex()])
		return sections
	})
	s.wordChanged(v)
}

func (s *Shell) openWordPageSettings(v *wordDocument, tab int) {
	sec := v.editor.Document.Sections[v.editor.SectionIndex()]
	out := wordPageSettings{open: true, tab: tab, paper: "自定义大小", orientation: "纵向",
		width: wordCentimeters(sec.PageWTwips), height: wordCentimeters(sec.PageHTwips),
		header: wordCentimeters(sec.HeaderTwips), footer: wordCentimeters(sec.FooterTwips), firstPage: sec.TitlePg}
	if sec.Landscape {
		out.orientation = "横向"
	}
	for i, n := range sec.Margins {
		out.margins[i] = wordCentimeters(n)
	}
	for _, paper := range wordPapers {
		if math.Abs(float64(sec.PageWTwips)/twipsPerCM-paper.w) < .05 && math.Abs(float64(sec.PageHTwips)/twipsPerCM-paper.h) < .05 {
			out.paper = paper.name
			break
		}
	}
	v.pageSetup = out
}

func (s *Shell) drawWordPageSettings(c *ui.Context, v *wordDocument) {
	p := &v.pageSetup
	if !p.open {
		return
	}
	widget.DialogWithTab(c, &widget.DialogSpec{Title: "页面设置", Width: 520, Centered: true, Tabs: []string{"页边距", "纸张", "版式"},
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				switch tab {
				case 1:
					var papers []string
					for _, paper := range wordPapers {
						papers = append(papers, paper.name)
					}
					papers = append(papers, "自定义大小")
					wordField(c, "纸张大小", func() {
						if ui.Select(c, &p.paper, wordOptions(papers, nil)).A11yLabel("纸张大小").Layout(uilayout.Stretch()).Changed() {
							for _, paper := range wordPapers {
								if paper.name == p.paper {
									p.width, p.height = fmt.Sprint(paper.w), fmt.Sprint(paper.h)
									break
								}
							}
						}
					})
					ui.Row(c, func() {
						wordTextField(c, "宽度（厘米）", &p.width)
						wordTextField(c, "高度（厘米）", &p.height)
					}, uilayout.Gap(12))
				case 2:
					ui.Checkbox(c, "首页不同", &p.firstPage)
					ui.Row(c, func() { wordTextField(c, "页眉距边界", &p.header); wordTextField(c, "页脚距边界", &p.footer) }, uilayout.Gap(12))
				default:
					label(c, "页边距（厘米）", 13, s.palette().Ink2)
					ui.Row(c, func() { wordTextField(c, "上", &p.margins[0]); wordTextField(c, "下", &p.margins[2]) }, uilayout.Gap(12))
					ui.Row(c, func() { wordTextField(c, "左", &p.margins[3]); wordTextField(c, "右", &p.margins[1]) }, uilayout.Gap(12))
					wordSelectField(c, "方向", &p.orientation, ui.Opts("纵向", "横向"))
				}
			}, uilayout.Pad(16), uilayout.Gap(10))
		}, OnOK: func() bool {
			w, h := wordTwips(p.width), wordTwips(p.height)
			var m [4]int
			for i, n := range p.margins {
				m[i] = max(0, wordTwips(n))
			}
			landscape := p.orientation == "横向"
			pw, ph := w, h
			if landscape && pw < ph {
				pw, ph = ph, pw
			}
			if pw-m[1]-m[3] < 400 || ph-m[0]-m[2] < 400 || w > 100000 || h > 100000 {
				widget.Toast("纸张尺寸须大于页边距")
				return false
			}
			s.changeWordPage(v, func(sec *docx.Section) {
				sec.PageWTwips, sec.PageHTwips, sec.Landscape, sec.Margins = w, h, landscape, m
				sec.HeaderTwips, sec.FooterTwips = max(0, wordTwips(p.header)), max(0, wordTwips(p.footer))
				sec.TitlePg = p.firstPage
			})
			return true
		},
	}, &p.open, p.tab)
}

func (s *Shell) wordPageMenu(c *ui.Context, bounds geom.Rect, title string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	var items []widget.MenuItem
	add := func(label string, apply func(*docx.Section)) {
		items = append(items, widget.MenuItem{Label: label, Run: func() { s.changeWordPage(v, apply); c.Invalidate() }})
	}
	tab := 0
	switch title {
	case "水印":
		s.wordWatermarkMenu(c, v, bounds)
		return true
	case "背景":
		s.wordBackgroundMenu(c, v, bounds)
		return true
	case "页边距":
		for _, margin := range []struct {
			label                string
			vertical, horizontal float64
		}{{"普通", 2.54, 3.18}, {"窄", 1.27, 1.27}, {"适中", 2.54, 1.91}, {"宽", 2.54, 5.08}} {
			add(margin.label, func(sec *docx.Section) {
				v, h := int(math.Round(margin.vertical*twipsPerCM)), int(math.Round(margin.horizontal*twipsPerCM))
				sec.Margins = [4]int{v, h, v, h}
			})
		}
	case "纸张方向":
		add("纵向", func(sec *docx.Section) { sec.Landscape = false })
		add("横向", func(sec *docx.Section) { sec.Landscape = true })
	case "纸张大小":
		tab = 1
		for _, paper := range wordPapers {
			add(paper.name, func(sec *docx.Section) {
				sec.PageWTwips, sec.PageHTwips = int(math.Round(paper.w*twipsPerCM)), int(math.Round(paper.h*twipsPerCM))
			})
		}
	default:
		return false
	}
	items = append(items, widget.MenuItem{Label: "自定义设置…", Run: func() { s.openWordPageSettings(v, tab); c.Invalidate() }})
	widget.OpenMenu(c, title, items, geom.Pt(bounds.X, bounds.Y+bounds.H+3))
	return true
}

func wordViewTitle(i int) wordViewMode {
	switch i {
	case 1:
		return wordOutline
	case 2:
		return wordReading
	case 3:
		return wordWeb
	default:
		return wordPage
	}
}

func wordDocumentDefaultName(title string) string {
	name := strings.TrimSpace(title)
	if name == "" {
		name = "未命名文字文档"
	}
	if !strings.HasSuffix(strings.ToLower(name), ".docx") {
		name += ".docx"
	}
	return name
}
