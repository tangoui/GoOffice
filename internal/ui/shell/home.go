package shell

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/appinfo"
	"gooffice/internal/core/kind"
	"gooffice/internal/core/store"
	"gooffice/internal/ui/widget"
)

var white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}

func (s *Shell) drawHome(c *ui.Context) {
	p := s.palette()
	width := min(1000, c.Size().W-260)
	ui.Row(c, func() {
		s.homeRail(c)
		ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
		ui.Scroll(c, func() {
			ui.Column(c, func() {
				ui.Row(c, func() {
					s.symbol(c, "find", 16, p.Ink3)
					ui.Input(c, &s.homeQuery).Placeholder("搜索最近文件").Borderless().Bg(p.Panel).
						Layout(layout.H(38), layout.Grow(1), layout.MinW(0)).Changed()
				}, layout.Size(min(560, width), 40), layout.Middle(), layout.Gap(8), layout.PadVH(0, 12)).
					Bg(p.Panel).Border(1, p.Line).Radius(10)
				s.homeNew(c, width)
				if c.Size().W <= 1100 {
					s.recentSection(c, width)
					s.homeTools(c, width)
				} else {
					ui.Row(c, func() {
						s.recentSection(c, width-280)
						s.homeTools(c, 260)
					}, layout.Gap(20), layout.NoStretch())
				}
			}, layout.W(width), layout.Gap(24), layout.Shrink(0), layout.NoStretch())
		}, layout.Grow(1), layout.MinW(0), layout.AlignItems(layout.AlignCenter),
			layout.Padding(geom.Insets{Top: 22, Bottom: 30}))
	}, layout.Grow(1), layout.MinH(0))
}

func (s *Shell) homeRail(c *ui.Context) {
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			ui.Row(c, func() { label(c, "G", 12.8, white).Weight(text.Weight(700)) },
				layout.Size(26, 26), layout.Center(), layout.Middle()).Bg(p.Accent).Radius(7)
			label(c, appinfo.Name, 15.2, p.Ink).Weight(text.Weight(700))
		}, layout.Padding(geom.Insets{Top: 2, Left: 8, Right: 8, Bottom: 12}), layout.Middle(), layout.Gap(9))
		newButton := ui.Row(c, func() { label(c, "＋ 新建", 14, p.OnAccent).Weight(text.Weight(600)) },
			layout.H(38), layout.Center(), layout.Middle(), layout.Margin(geom.Insets{Bottom: 8})).Bg(p.Accent).Radius(8)
		if buttonHit(c, newButton, "新建", false, p.AccentH).Clicked {
			r := newButton.Rect()
			widget.OpenMenu(c, "新建", s.newMenuItems(), geom.Pt(r.X, r.Y+r.H+4))
		}
		s.homeNav(c, "最近", "clock", !s.homeStars, "", fmt.Sprint(len(s.st.Recents(kind.Home))), func() { s.homeStars = false })
		s.homeNav(c, "星标", "star", s.homeStars, "", "", func() { s.homeStars = true })
		s.homeNav(c, "本机文件", "folder", false, "", "", func() { s.chooseFiles(kind.Home) })
		s.homeNav(c, "PDF 工具", "box", false, "", "", func() { s.openPDFTools("merge") })
		s.homeNav(c, "转给 AI", "ai", false, "", "", s.openAI)
		ui.Div(c, layout.Grow(1))
		s.homeNav(c, "深浅色", "moon", false, "", "", s.toggleTheme)
		s.homeNav(c, "设置", "gear", false, "", "", func() { s.openSettings(0) })
	}, layout.W(199), layout.Shrink(0), layout.PadVH(14, 10), layout.Gap(2)).Bg(p.Panel)
}

func (s *Shell) homeNav(c *ui.Context, title, icon string, current bool, stage, count string, run func()) {
	p := s.palette()
	ink := p.Ink2
	if current {
		ink = p.Accent
	}
	box := ui.Row(c, func() {
		s.symbol(c, icon, 16, ink)
		name := label(c, title, 13.4, ink).Layout(layout.Grow(1))
		if current {
			name.Weight(text.Weight(600))
		}
		if count != "" {
			label(c, count, 11.5, p.Ink3)
		}
	}, layout.H(34), layout.PadVH(0, 10), layout.Gap(10), layout.Middle()).Radius(7)
	if current {
		box.Bg(p.AccentSoft).A11yState(a11y.Selected)
	}
	hit := buttonHit(c, box, title, stage != "", p.Hover)
	s.controlTip(c, box, hit, title, "", stage)
	if hit.Clicked && run != nil {
		run()
		c.Invalidate()
	}
}

func (s *Shell) homeNew(c *ui.Context, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			label(c, "新建", 14.7, p.Ink).Weight(text.Weight(700))
			label(c, "空白文档或从模板开始，模板都在本机", 12.2, p.Ink3)
			ui.Div(c, layout.Grow(1))
			more := ui.Row(c, func() { label(c, "更多模板 ›", 12.5, p.Accent) })
			hit := buttonHit(c, more, "更多模板 ›", true, p.Hover)
			s.controlTip(c, more, hit, "更多模板", "", "M5")
		}, layout.Gap(8), layout.Middle())
		cards := []struct {
			k        kind.Kind
			title    string
			template bool
		}{
			{kind.DOC, "文字文档", false}, {kind.XLS, "表格", false}, {kind.PPT, "演示", false},
			{kind.PDF, "打开 PDF", false}, {kind.DOC, "会议纪要", true}, {kind.XLS, "销售报表", true},
		}
		if c.Size().W <= 1100 {
			for row := range 2 {
				ui.Row(c, func() {
					for _, card := range cards[row*3 : row*3+3] {
						s.homeCard(c, card.k, card.title, card.template, (width-24)/3)
					}
				}, layout.Gap(12))
			}
			return
		}
		ui.Row(c, func() {
			base := (width - 60) / 5.8
			for _, card := range cards {
				w := base
				if card.template {
					w *= .9
				}
				s.homeCard(c, card.k, card.title, card.template, w)
			}
		}, layout.Gap(12), layout.NoStretch())
	}, layout.Gap(10))
}

func (s *Shell) homeCard(c *ui.Context, k kind.Kind, title string, template bool, width float32) {
	p := s.palette()
	accent := p.Kind(k)
	box := ui.Column(c, func() {
		previewWidth := width - 22
		preview := ui.Column(c, func() {
			if template {
				for i := range 6 {
					w, h, fill := previewWidth*.72, float32(4), p.Line
					if i == 0 {
						w, h, fill = w*.6, 8, accent
					} else if i == 2 || i == 5 {
						w *= .7
					}
					ui.Div(c, layout.Size(w, h)).Bg(fill).Radius(2)
				}
				return
			}
			pw, ph := previewWidth*.46, previewWidth*.46*1.3
			if k == kind.PPT {
				pw, ph = previewWidth*.66, previewWidth*.66*10/16
			}
			ui.Row(c, func() { label(c, "＋", 22.4, accent).Weight(text.Light) }, layout.Size(pw, ph), layout.Center(), layout.Middle()).
				Bg(p.Paper).Radius(3).Shadow([]paint.Shadow{{Y: 2, Blur: 6, Color: color.NRGBA{A: 31}}})
		}, layout.Size(previewWidth, previewWidth*.75), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Gap(5)).Radius(6).Bg(p.Panel2)
		if template {
			preview.Bg(p.Paper).Border(1, p.Hair)
		}
		ui.Row(c, func() {
			if !template {
				s.drawBadge(c, k, 21, 18, 8.96)
			}
			label(c, title, 13.4, p.Ink).Weight(text.Weight(600)).Layout(layout.Grow(1))
			if template {
				label(c, "模板", 11, p.Ink3)
			}
		}, layout.H(20), layout.Gap(7), layout.Middle())
	}, layout.W(width), layout.Pad(10), layout.Gap(8), layout.Shrink(0)).Bg(p.Panel).Border(1, p.Line).Radius(10)
	hit := buttonHit(c, box, title, template, p.Panel)
	if template {
		s.controlTip(c, box, hit, title, "", "M5")
	} else if hit.Clicked {
		if k == kind.PDF {
			s.chooseFiles(k)
		} else {
			s.ws.New(k)
		}
		c.Invalidate()
	}
}

func (s *Shell) homeRecents() []store.Recent {
	query := strings.ToLower(strings.TrimSpace(s.homeQuery))
	var matches []store.Recent
	for _, recent := range s.st.Recents(s.homeFilter) {
		if (!s.homeStars || recent.Starred) && strings.Contains(strings.ToLower(filepath.Base(recent.Path)), query) {
			matches = append(matches, recent)
		}
	}
	return matches
}

func (s *Shell) recentSection(c *ui.Context, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		ui.Row(c, func() {
			label(c, "最近打开", 14.7, p.Ink).Weight(text.Weight(700)).Layout(layout.Margin(geom.Insets{Right: 6}))
			for _, k := range []kind.Kind{kind.Home, kind.DOC, kind.XLS, kind.PPT, kind.PDF} {
				title := k.Label()
				if k == kind.Home {
					title = "全部"
				}
				ink, bg, border := p.Ink2, p.Panel, p.Line
				if s.homeFilter == k {
					ink, bg, border = p.Accent, p.AccentSoft, p.Accent
				}
				box := ui.Row(c, func() { label(c, title, 11.8, ink) }, layout.H(24), layout.PadVH(0, 10), layout.Middle()).
					Bg(bg).Border(1, border).Radius(12)
				if buttonHit(c, box, title, false, bg).Clicked {
					s.homeFilter = k
					c.Invalidate()
				}
			}
		}, layout.Gap(6), layout.Middle())
		ui.Column(c, func() {
			s.recentRow(c, nil)
			rows := s.homeRecents()
			if len(rows) == 0 {
				msg := "没有找到匹配的文件"
				if s.homeStars {
					msg = "还没有星标文件，点文件右侧的星星就能加上"
				}
				ui.Row(c, func() { label(c, msg, 12.8, p.Ink3) }, layout.H(55), layout.Center(), layout.Middle())
			}
			for _, recent := range rows {
				ui.Key(c, recent.Path, func() { s.recentRow(c, &recent) })
			}
		}).Bg(p.Panel).Border(1, p.Line).Radius(10).Clip()
	}, layout.W(width), layout.Gap(10), layout.Shrink(0))
}

func (s *Shell) recentRow(c *ui.Context, recent *store.Recent) {
	p := s.palette()
	name, location, opened, size := "名称", "位置", "打开时间", "大小"
	ink := p.Ink3
	if recent != nil {
		name, location = filepath.Base(recent.Path), displayDirectory(recent.Path)
		opened, size = recentDate(recent.Opened), recentSize(recent.Path)
		ink = p.Ink
		if recent.Missing {
			ink, location = p.Ink3, "文件已移动或删除"
		}
	}
	row := ui.Row(c, func() {
		ui.Row(c, func() {
			if recent != nil {
				s.drawBadge(c, recent.Kind, 21, 18, 8.96)
			}
		}, layout.W(24), layout.Shrink(0))
		fontSize := float32(13.3)
		if recent == nil {
			fontSize = 11.5
		}
		label(c, name, fontSize, ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
		for _, el := range []struct {
			title string
			width float32
		}{{location, 110}, {opened, 86}, {size, 64}} {
			label(c, el.title, 12, p.Ink3).Ellipsis().Layout(layout.W(el.width), layout.Shrink(0))
		}
		star := ui.Row(c, func() {
			if recent != nil {
				icon, tint := "star", p.Ink4
				if recent.Starred {
					icon, tint = "starf", color.NRGBA{R: 0xf5, G: 0xa6, B: 0x23, A: 255}
				}
				s.symbol(c, icon, 16, tint)
			}
		}, layout.Size(24, 24), layout.Center(), layout.Middle(), layout.Shrink(0)).Radius(5)
		if recent != nil && buttonHit(c, star, "星标 "+name, false, p.Line).Clicked {
			s.starRecent(*recent)
			c.Invalidate()
		}
	}, layout.H(40), layout.PadVH(0, 12), layout.Middle(), layout.Gap(10)).
		PaintOver(func(l *paint.List, r geom.Rect) {
			l.Fill(geom.R(r.X, r.Y, r.W, 1), geom.Rad(0), p.Hair)
		})
	if recent == nil {
		row.Style(layout.H(34)).Bg(p.Panel2)
		return
	}
	hit := buttonHit(c, row, name, false, p.Hover)
	if hit.Clicked {
		s.openRecent(recent.Path, recent.Missing)
		c.Invalidate()
	}
	if hit.Hovered && !widget.MenuOpen(c) {
		widget.TipAt(c, row.Rect(), name, "", recent.Path)
	}
	if pos, ok := c.ContextMenuFor(row.ID()); ok {
		widget.OpenMenu(c, "最近文件", s.recentContext(c, *recent), pos)
	}
}

func (s *Shell) starRecent(r store.Recent) {
	if err := s.st.SetStarred(r.Path, !r.Starred); err != nil {
		widget.Toast("无法更新星标：" + err.Error())
	}
}

func (s *Shell) recentContext(c *ui.Context, r store.Recent) []widget.MenuItem {
	star, icon := "加星标", "star"
	if r.Starred {
		star, icon = "取消星标", "starf"
	}
	return []widget.MenuItem{
		{Label: "打开", Icon: "open", Run: func() { s.openRecent(r.Path, r.Missing) }},
		{Label: "在新窗口中打开", Stage: stageForKind(r.Kind)},
		{Separator: true},
		{Label: star, Icon: icon, Run: func() { s.starRecent(r) }},
		{Label: "复制文件路径", Icon: "copy", Run: func() { c.Window().WriteClipboard(r.Path) }},
		{Label: s.finderLabel(), Icon: "folder", Disabled: r.Missing, Run: func() { s.reveal(r.Path) }},
		{Separator: true},
		{Label: "从列表中移除", Icon: "trash", Run: func() { s.removeRecent(r.Path) }},
	}
}

func recentDate(date time.Time) string {
	now := time.Now()
	if now.Format("2006-01-02") == date.Format("2006-01-02") {
		return "今天 " + date.Format("15:04")
	}
	if now.AddDate(0, 0, -1).Format("2006-01-02") == date.Format("2006-01-02") {
		return "昨天 " + date.Format("15:04")
	}
	return date.Format("1 月 2 日")
}

func displayDirectory(path string) string {
	dir := filepath.Dir(path)
	if home, err := os.UserHomeDir(); err == nil {
		if relative, err := filepath.Rel(home, dir); err == nil && filepath.IsLocal(relative) {
			if relative == "." {
				return "~"
			}
			return "~" + string(filepath.Separator) + relative
		}
	}
	return dir
}

func recentSize(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return "—"
	}
	n := float64(fi.Size())
	if n >= 1024*1024 {
		return fmt.Sprintf("%.1f MB", n/(1024*1024))
	}
	if n >= 1024 {
		return fmt.Sprintf("%.0f KB", n/1024)
	}
	return fmt.Sprintf("%d B", fi.Size())
}

var homeTools = []struct {
	title, description, icon, stage string
	k                               kind.Kind
}{
	{"合并 PDF", "多个文件拼成一个", "merge", "", kind.PDF},
	{"拆分 PDF", "按页码拆成多个", "split", "", kind.PDF},
	{"压缩 PDF", "图片多的能小一大半", "zip", "", kind.PDF},
	{"PDF 转 Word", "保留排版，可继续编辑", "conv", "M5", kind.DOC},
	{"扫描件识别", "让扫描件能搜索、复制", "ocr", "M5", kind.XLS},
	{"签名", "手写签名放到任意页", "sign", "", kind.Home},
	{"转给 AI", "任何文档转成 Markdown", "ai", "", kind.AI},
}

func (s *Shell) homeTools(c *ui.Context, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		label(c, "常用工具", 14.7, p.Ink).Weight(text.Weight(700))
		ui.Column(c, func() {
			for _, tool := range homeTools {
				box := ui.Row(c, func() {
					ui.Row(c, func() { s.symbol(c, tool.icon, 16, p.Kind(tool.k)) },
						layout.Size(28, 28), layout.Center(), layout.Middle()).Bg(p.KindSoft(tool.k)).Radius(7)
					ui.Column(c, func() {
						label(c, tool.title, 13.1, p.Ink).Weight(text.Weight(600))
						label(c, tool.description, 11.5, p.Ink3)
					})
				}, layout.H(45), layout.PadVH(5, 8), layout.Middle(), layout.Gap(10)).Radius(7)
				hit := buttonHit(c, box, tool.title, tool.stage != "", p.Hover)
				s.controlTip(c, box, hit, tool.title, "", tool.stage)
				if tool.stage == "" && hit.Clicked {
					s.run(c, tool.icon)
				}
			}
		}, layout.Pad(8)).Bg(p.Panel).Border(1, p.Line).Radius(10)
		ui.Column(c, func() {
			label(c, "把文件拖到这里打开", 12.5, p.Ink3)
			label(c, "PDF · Word · Excel · PPT · Markdown · 图片", 12.5, p.Ink3)
		}, layout.Pad(14), layout.AlignItems(layout.AlignCenter)).
			Radius(10).DashedBorder(1.5, p.Line2)
	}, layout.W(width), layout.Gap(8), layout.Shrink(0))
}
