package shell

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/chinesetype"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

type wordChineseState struct {
	open                        bool
	action, text, value, choice string
	rows, columns               string
}

var wordChineseActions = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"convert": i18n.T("m6d.hanConvert"), "ruby": i18n.T("m6d.pinyin"),
		"enclose": i18n.T("m6d.enclose"), "combine": i18n.T("m6d.combine"),
		"grid": i18n.T("m6d.manuscript"),
	}
})

func (s *Shell) registerWordChinese(add func(command.Command)) {
	for action, label := range wordChineseActions() {
		add(command.Command{ID: "d:chinese:" + action, Label: label, Enabled: func() bool {
			return s.wordReady() && !s.activeDocument().editor.Document.Settings.ReadOnly
		},
			Run: func(string) { s.openWordChinese(s.activeDocument(), action) }})
	}
}

func (s *Shell) wordChineseTabs(tabs []ribbon.Tab) []ribbon.Tab {
	return append(slices.Clone(tabs), ribbon.Tab{Name: "m6d.chineseType", Items: []ribbon.Item{
		ribbon.B(i18n.T("m6d.hanConvert"), "conv", "d:chinese:convert"),
		ribbon.B(i18n.T("m6d.pinyin"), "text", "d:chinese:ruby"),
		ribbon.B(i18n.T("m6d.enclose"), "num", "d:chinese:enclose"),
		ribbon.B(i18n.T("m6d.combine"), "layout", "d:chinese:combine"),
		ribbon.Sep(),
		ribbon.B(i18n.T("m6d.manuscript"), "grid", "d:chinese:grid"),
	}})
}

func (s *Shell) openWordChinese(v *wordDocument, action string) {
	editor := v.editor
	text := editor.SelectedText()
	state := wordChineseState{open: true, action: action, text: text}
	if action == "grid" {
		section := editor.Document.Sections[editor.SectionIndex()]
		state.rows, state.columns = "20", "20"
		state.choice = section.Grid.Type
		if section.Grid.LinePitch > 0 {
			h := section.PageHTwips - section.Margins[0] - section.Margins[2]
			state.rows = strconv.Itoa(h / section.Grid.LinePitch)
		}
		if pitch := section.Grid.CharacterPitch(11); pitch > 0 {
			w := section.PageWTwips - section.Margins[1] - section.Margins[3]
			state.columns = strconv.Itoa(int(float64(w)/20/pitch + .5))
		}
	} else {
		if action != "enclose" && text == "" || action != "convert" && strings.ContainsAny(text, "\n\t") {
			widget.Toast(i18n.T("m6d.selectText"))
			return
		}
		switch action {
		case "convert":
			state.choice = "s2t"
		case "ruby":
			state.value = chinesetype.Pinyin(text)
		case "enclose":
			state.choice = "\u25cb"
		case "combine":
			state.choice = "none"
		}
	}
	v.chinese = state
}

func (s *Shell) drawWordChinese(c *ui.Context, v *wordDocument) {
	d := &v.chinese
	if !d.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: wordChineseActions()[d.action], Width: 455, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch d.action {
				case "convert":
					wordSelectField(c, i18n.T("m6d.convertTo"), &d.choice, wordOptions(
						[]string{"s2t", "s2tw", "s2hk", "t2s", "tw2s", "hk2s"},
						[]string{i18n.T("m6d.traditional"), i18n.T("m6d.taiwanTerms"), i18n.T("m6d.hongKongTerms"),
							i18n.T("m6d.simplified"), i18n.T("m6d.fromTaiwan"), i18n.T("m6d.fromHongKong")}))
				case "ruby":
					wordTextField(c, i18n.T("m6d.baseText"), &d.text)
					wordTextField(c, i18n.T("m6d.pinyin"), &d.value)
				case "enclose":
					wordTextField(c, i18n.T("m6d.baseText"), &d.text)
					wordSelectField(c, i18n.T("m6d.enclosureShape"), &d.choice, wordOptions([]string{"\u25cb", "\u25a1", "\u25b3", "\u25c7"},
						[]string{i18n.T("m6d.circle"), i18n.T("ribbon.toolbar.square"), i18n.T("m6d.triangle"), i18n.T("m6d.diamond")}))
				case "combine":
					wordSelectField(c, i18n.T("m6d.brackets"), &d.choice, wordOptions([]string{"none", "round", "square", "angle", "curly"},
						[]string{i18n.T("ribbon.toolbar.none"), i18n.T("m6d.roundBrackets"), i18n.T("m6d.squareBrackets"), i18n.T("m6d.angleBrackets"), i18n.T("m6d.curlyBrackets")}))
				case "grid":
					wordSelectField(c, i18n.T("m6d.gridStyle"), &d.choice, wordOptions([]string{"", "linesAndChars", "lines"},
						[]string{i18n.T("ribbon.toolbar.none"), i18n.T("ribbon.toolbar.grid"), i18n.T("m6d.ruled")}))
					if d.choice != "" {
						wordTextField(c, i18n.T("m6d.rowsPerPage"), &d.rows)
						if d.choice == "linesAndChars" {
							wordTextField(c, i18n.T("m6d.charactersPerRow"), &d.columns)
						}
					}
				}
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if err := s.applyWordChinese(v); err != nil {
				widget.Toast(err.Error())
				return false
			}
			s.wordChanged(v)
			return true
		},
	}, &d.open)
}

func (s *Shell) applyWordChinese(v *wordDocument) error {
	d, e := &v.chinese, v.editor
	if d.action == "convert" {
		if err := e.ConvertChinese(d.choice); err != nil {
			return i18n.Error("m6d.invalidTypeValue")
		}
		return nil
	}
	if d.action == "grid" {
		section := e.SectionIndex()
		rows, _ := strconv.Atoi(d.rows)
		cols, _ := strconv.Atoi(d.columns)
		grid, err := docx.NewManuscriptGrid(e.Document.Sections[section], d.choice, rows, cols)
		if err != nil {
			return i18n.Error("m6d.invalidTypeValue")
		}
		e.EditSections(func(sections []docx.Section) []docx.Section {
			sections[section].Grid = grid
			return sections
		})
		return nil
	}
	if strings.TrimSpace(d.text) == "" || strings.ContainsAny(d.text, "\n\r\t") {
		return i18n.Error("m6d.invalidTypeValue")
	}
	run := &docx.Run{Text: d.text, Props: e.CurrentFont()}
	switch d.action {
	case "ruby":
		if strings.TrimSpace(d.value) == "" {
			return i18n.Error("m6d.invalidTypeValue")
		}
		run.Ruby = d.value
	case "enclose":
		if len([]rune(d.text)) > 3 || strings.ContainsAny(d.text, ",()\\") {
			return i18n.Error("m6d.invalidTypeValue")
		}
		run.Enclosure = d.choice
	case "combine":
		if len([]rune(d.text)) < 2 || len([]rune(d.text)) > 12 {
			return i18n.Error("m6d.invalidTypeValue")
		}
		run.Props.Combine, run.Props.CombineBrackets = true, d.choice
	}
	e.InsertInline(run)
	return nil
}
