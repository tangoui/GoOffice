package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/i18n"
	"gooffice/internal/ui/keys"
	"gooffice/internal/ui/widget"
)

var settingSections = [][2]string{{"常规", "gear"}, {"外观", "moon"}, {"保存与备份", "save"}, {"编辑", "text"}, {"快捷键", "cmd"}, {"关于", "info"}}

var languageOptions = []ui.Option{
	{Value: "zh-CN", Label: "简体中文"},
	{Value: "zh-TW", Label: "繁體中文"},
	{Value: "en", Label: "English"},
	{Value: "ja", Label: "日本語"},
	{Value: "ko", Label: "한국어"},
}

func (s *Shell) drawLanguageSetting(c *ui.Context) {
	name := i18n.T("settings.language.label")
	s.settingRow(c, name, "", func() {
		settings := s.st.Settings()
		options := append([]ui.Option{{Value: "system", Label: i18n.T("settings.language.system")}}, languageOptions...)
		value := settings.Locale
		if value == "" {
			value = "system"
		}
		if !ui.Select(c, &value, options).Width(180).A11yLabel(name).Changed() {
			return
		}
		if value == "system" {
			value = ""
		}
		i18n.SetLocale(value)
		settings.Locale = value
		if err := s.st.SaveSettings(settings); err != nil {
			widget.Toast(i18n.T("settings.saveError", "error", err))
		}
		c.Invalidate()
	})
}

func (s *Shell) openSettings(tab int) {
	s.settingsOpen, s.settingsTab = true, tab
	s.about.showLicenses = false
}

func (s *Shell) toggleTheme() {
	name := "dark"
	if s.palette().App.R == 0x17 {
		name = "light"
	}
	s.changeTheme(name)
}

func (s *Shell) changeTheme(name string) {
	s.SetTheme(name)
	v := s.st.Settings()
	v.Theme = name
	if err := s.st.SaveSettings(v); err != nil {
		widget.Toast("无法保存设置：" + err.Error())
	}
}

func (s *Shell) changeChrome(name string) {
	p := keys.Current()
	switch name {
	case "mac":
		p = keys.Mac
	case "win":
		p = keys.Win
	}
	s.SetChrome(p)
	v := s.st.Settings()
	v.Chrome = name
	if err := s.st.SaveSettings(v); err != nil {
		widget.Toast("无法保存设置：" + err.Error())
	}
}

func (s *Shell) drawSettings(c *ui.Context) {
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: i18n.T("settings.title"), Width: 680, OK: i18n.T("settings.done"), NoCancel: true, Centered: true, Body: func(c *ui.Context, _ int) {
		ui.Row(c, func() {
			ui.Column(c, func() {
				for i, section := range settingSections {
					active := i == s.settingsTab
					box := ui.Row(c, func() {
						s.symbol(c, section[1], 15, p.Ink2)
						t := label(c, section[0], 13, p.Ink2)
						if active {
							t.Color(p.Ink).Weight(text.Weight(600))
						}
					}, layout.H(32), layout.Middle(), layout.Gap(8), layout.PadVH(0, 10)).Radius(6)
					if active {
						box.Bg(p.Panel).A11yState(a11y.Selected)
					}
					if buttonHit(c, box, section[0], false, p.Hover).Clicked {
						s.settingsTab = i
						c.Invalidate()
					}
				}
			}, layout.W(149), layout.Shrink(0), layout.PadVH(10, 8)).Bg(p.Panel2)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Scroll(c, func() {
				label(c, settingSections[s.settingsTab][0], 15, p.Ink).Weight(text.Weight(700)).
					Layout(layout.Margin(geom.Insets{Bottom: 6}))
				s.drawSettingsSection(c)
			}, layout.H(400), layout.Grow(1), layout.MinW(0), layout.PadVH(16, 20))
		}, layout.H(400))
	}}, &s.settingsOpen)
}

func (s *Shell) drawSettingsSection(c *ui.Context) {
	p := s.palette()
	v := s.st.Settings()
	switch s.settingsTab {
	case 0:
		s.stagedSetting(c, "启动时打开", "", "首页", "M5")
		s.stagedSetting(c, "默认保存格式", "选 Office 格式，别人用 Word、Excel 都能打开", "Office 格式（.docx / .xlsx / .pptx）", "M5")
		s.drawLanguageSetting(c)
		s.stagedSetting(c, "默认打开 PDF", "把本应用设为 PDF 的默认打开方式", "设为默认", "M5")
	case 1:
		s.settingRow(c, "主题", "", func() {
			s.segment(c, v.Theme, [][2]string{{"system", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"}}, s.changeTheme)
		})
		s.settingRow(c, "界面风格", "", func() {
			s.segment(c, v.Chrome, [][2]string{{"auto", "自动"}, {"mac", "Mac"}, {"win", "Windows"}}, s.changeChrome)
		})
		s.stagedSetting(c, "界面字号", "", "标准", "M5")
		s.stagedSetting(c, "功能区按钮", "", "图标和文字", "M5")
		s.settingRow(c, "功能区", "双击选项卡也可以收起", func() {
			title := "收起功能区"
			if s.collapsed {
				title = "展开功能区"
			}
			if ui.Button(c, title).AutoInsertSpace(false).Clicked() {
				s.collapsed = !s.collapsed
			}
		})
	case 2:
		s.stagedSetting(c, "自动备份", "编辑时定时备份到本机，不会覆盖原文件", "已开启", "M5")
		s.stagedSetting(c, "备份间隔", "", "1 分钟", "M5")
		s.settingRow(c, "历史版本保留", "24 小时内全部，30 天内每日一份，更早每周一份", func() {})
		s.drawHistoryLimit(c)
		s.stagedSetting(c, "备份位置", "~/资料库/GoOffice/备份", "打开文件夹", "M5")
	case 3:
		s.stagedSetting(c, "输入时检查拼写", "", "已开启", "M3")
		s.stagedSetting(c, "自动替换为中文引号", "", "已开启", "M3")
		s.stagedSetting(c, "输入时自动编号", "输入“1.”加空格后自动开始编号", "已开启", "M3")
	case 4:
		seen := map[string]bool{}
		for _, command := range s.reg.Search("") {
			if command.Shortcut == "" || command.Label == "" || seen[command.Label] {
				continue
			}
			seen[command.Label] = true
			s.settingRow(c, command.Label, widget.StageHint(command.Stage), func() {
				label(c, keys.Label(command.Shortcut, s.chrome), 12, p.Ink3).Code()
			})
		}
	case 5:
		s.drawAbout(c)
	}
}

func (s *Shell) settingRow(c *ui.Context, title, desc string, control func()) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Column(c, func() {
			label(c, title, 13, p.Ink)
			if desc != "" {
				ui.Text(c, desc).Size(12).LineHeight(18).Color(p.Ink3)
			}
		}, layout.Grow(1), layout.MinW(0), layout.Gap(2))
		control()
	}, layout.Gap(16), layout.Middle(), layout.PadVH(11, 0))
	ui.Div(c, layout.H(1)).Bg(p.Hair)
}

func (s *Shell) stagedSetting(c *ui.Context, title, desc, value, stage string) {
	s.settingRow(c, title, desc, func() { s.settingControl(c, value, stage) })
}

func (s *Shell) settingControl(c *ui.Context, value, stage string) {
	p := s.palette()
	box := ui.Row(c, func() {
		label(c, value, 12.5, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
		chevron(c, p.Ink3)
	}, layout.Size(180, 30), layout.PadVH(0, 9), layout.Gap(5), layout.Middle()).
		Bg(p.Panel).Border(1, p.Line).Radius(6)
	hit := buttonHit(c, box, value, true, p.Hover)
	s.controlTip(c, box, hit, value, "", stage)
}

func (s *Shell) segment(c *ui.Context, current string, options [][2]string, run func(string)) {
	p := s.palette()
	ui.Row(c, func() {
		for _, option := range options {
			on := current == option[0]
			fg, bg := p.Ink2, p.Panel
			if on {
				fg, bg = p.OnAccent, p.Accent
			}
			box := ui.Row(c, func() { label(c, option[1], 13.4, fg) }, layout.H(28), layout.PadVH(0, 13), layout.Middle()).
				Radius(14).Bg(bg)
			if on {
				box.A11yState(a11y.Selected)
			}
			if buttonHit(c, box, option[1], false, bg).Clicked {
				run(option[0])
				c.Invalidate()
			}
		}
	}, layout.Pad(3), layout.Shrink(0)).Bg(p.Panel).Border(1, p.Line).Radius(18)
}
