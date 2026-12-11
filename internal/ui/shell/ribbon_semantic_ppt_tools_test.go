package shell

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/ooxml/smartart"
)

func pptSemanticToolsCases() []ribbonSemanticCase {
	var format ribbonSemanticCase
	for _, tc := range pptSemanticEditCases() {
		if tc.tab == "ribbon.tab.drawingTools" && tc.button == "大小和位置" {
			format = tc
			break
		}
	}
	format.tab, format.button = "ribbon.tab.home", "设置"
	format.path = []string{"设置", "设置对象格式"}

	diagram := semanticCase("insert", "智能图形")
	diagram.fill = func(*testing.T, *ui.Driver) {}
	diagram.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if apply {
			semanticDialogButton(t, d, i18n.T("slides.parity.smartArt.cycle"))
		} else {
			for _, n := range d.A11yFindAll(a11y.RoleButton, i18n.T("shell.commands.close")) {
				if n.Bounds.Y > 100 {
					d.Click(center(n.Bounds))
					d.Settle()
					return
				}
			}
			t.Fatal("SmartArt gallery close control unavailable")
		}
	}
	diagram.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, shape := range m.deck.Slides[0].Shapes {
			if frame, ok := shape.(*pptx.GraphicFrame); ok && frame.SmartArt != nil {
				semanticEqual(t, "diagram template", frame.SmartArt.Template(), smartart.Cycle)
				semanticEqual(t, "diagram node count", len(frame.SmartArt.Text()), 3)
				return
			}
		}
		t.Fatal("SmartArt frame missing")
	}

	language := semanticCase("review", "拼写检查", "设置语言")
	language.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleRadio, "日本語") }
	language.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "text language", pptSemanticText(t, m).Text.Paras[0].Runs[0].Language, "ja-JP")
	}

	spelling := semanticCase("review", "拼写检查", "检查拼写")
	var misspelledID int
	spelling.setup = func(t *testing.T, s *Shell) {
		v := s.activePPT()
		v.goTo(1, false)
		if !v.insertText("mispeling word", false) {
			t.Fatal("could not seed spelling issue")
		}
		misspelledID = v.view().Selected[0]
		v.edit = nil
		v.goTo(0, false)
	}
	spelling.fill = func(t *testing.T, d *ui.Driver) {
		label := fmt.Sprintf(i18n.T("slides.review.slide"), 2, "mispeling")
		if _, ok := d.A11yFind(a11y.RoleButton, label); !ok {
			t.Fatal("spelling report missing slide two issue")
		}
	}
	spelling.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if apply {
			click(t, d, a11y.RoleButton, fmt.Sprintf(i18n.T("slides.review.slide"), 2, "mispeling"))
		} else {
			semanticDialogButton(t, d, i18n.T("shell.commands.close"))
		}
	}
	spelling.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		v := s.activePPT()
		semanticEqual(t, "navigated to second slide", v.current() == v.p.Slides[1], true)
		if len(v.view().Selected) != 1 {
			t.Fatalf("selection = %v", v.view().Selected)
		}
		semanticEqual(t, "misspelled shape", v.view().Selected[0], misspelledID)
	}
	spelling.checkCancel = func(t *testing.T, s *Shell) {
		v := s.activePPT()
		semanticEqual(t, "closed without navigation", v.current() == v.p.Slides[0], true)
	}

	speech := semanticCase("review", "朗读", "显示朗读工具栏")
	speech.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "speech toolbar shown", s.activePPT().review.speech.open, true)
	}

	print := semanticCase("tools", "打印预览")
	var output chan []byte
	print.setup = func(_ *testing.T, s *Shell) {
		output = make(chan []byte, 1)
		s.pdf.print = func(data []byte, _ int) error { output <- data; return nil }
	}
	print.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleButton, "2") }
	print.confirm = i18n.T("shell.commands.print")
	print.checkUI = func(t *testing.T, _ *Shell, _ *ui.Driver) {
		select {
		case data := <-output:
			count, err := api.PageCount(t.Context(), bytes.NewReader(data), nil)
			if err != nil {
				t.Fatal(err)
			}
			semanticEqual(t, "two slides per page", count, 1)
		case <-time.After(10 * time.Second):
			t.Fatal("print callback did not receive a handout")
		}
	}
	print.checkCancel = func(t *testing.T, s *Shell) {
		semanticEqual(t, "print dialog closed", s.activePPT().print.open, false)
		select {
		case <-output:
			t.Fatal("cancel printed a document")
		default:
		}
	}

	settings := semanticCase("tools", "设置")
	settings.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleButton, i18n.T("settings.appearance"))
	}
	settings.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if apply {
			click(t, d, a11y.RoleButton, i18n.T("settings.dark"))
		}
		semanticDialogButton(t, d, i18n.T("settings.done"))
	}
	settings.checkCancel = func(t *testing.T, s *Shell) {
		if s.st.Settings().Theme == "dark" {
			t.Fatal("closing settings changed the theme")
		}
	}
	settings.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "saved appearance setting", s.st.Settings().Theme, "dark")
		semanticEqual(t, "settings dialog closed", s.settingsOpen, false)
	}

	return []ribbonSemanticCase{format, diagram, language, spelling, speech, print, settings,
		semanticMacroCase("tools", "宏管理器"),
		semanticMacroSecurityCase("宏安全性", "slides.parity.blockMacros")}
}
