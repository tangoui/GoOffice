package shell

import (
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) registerWordParity(add func(command.Command)) {
	for _, entry := range []struct {
		id, label string
		edit      bool
	}{
		{"d:blank-page", "doc.parity.blankPage", true},
		{"d:date", "ribbon.toolbar.date", true},
		{"d:toc:update", "word.insert.updateTable", false},
		{"d:note:prev", "doc.parity.prevFootnote", false},
		{"d:note:next", "doc.parity.nextFootnote", false},
		{"d:note:prev-end", "doc.parity.prevEndnote", false},
		{"d:note:next-end", "doc.parity.nextEndnote", false},
		{"d:review-display", "doc.parity.reviewDisplay", false},
		{"d:macro-security", "doc.parity.macroSecurity", false},
		{"d:addins", "doc.parity.addins", false},
	} {
		add(command.Command{ID: entry.id, Label: i18n.T(entry.label), Enabled: func() bool {
			return s.wordReady() && (!entry.edit || !s.activeDocument().editor.Document.Settings.ReadOnly)
		}, Run: func(string) { s.runWordParity(entry.id) }})
	}
}

func (s *Shell) runWordParity(id string) {
	v := s.activeDocument()
	e := v.editor
	switch id {
	case "d:blank-page":
		e.InsertInline(&docx.Run{Text: "\n\n", Props: e.CurrentFont(), BreakTypes: map[int]string{0: "page", 1: "page"}})
		s.wordChanged(v)
	case "d:date":
		e.Paste(time.Now().Format(i18n.T("format.date")))
		s.wordChanged(v)
	case "d:toc:update":
		e.UpdateTOC()
	case "d:note:prev", "d:note:next", "d:note:prev-end", "d:note:next-end":
		s.travelWordNote(v, strings.HasSuffix(id, "-end"), strings.HasPrefix(id, "d:note:next"))
	case "d:review-display":
		s.flags["docCmt"] = !s.flags["docCmt"]
	case "d:macro-security", "d:addins":
		v.parityDialog = id
	}
}

func (s *Shell) travelWordNote(v *wordDocument, endnote, next bool) {
	var notes []docview.NoteAnchor
	for _, anchor := range v.editor.NoteAnchors() {
		if anchor.Endnote == endnote {
			notes = append(notes, anchor)
		}
	}
	if len(notes) == 0 {
		return
	}
	// The current note is identified by its reference even while the page is
	// scrolled to the note body.
	caret := v.editor.Selection.Focus
	target := notes[0]
	if next {
		for _, anchor := range notes {
			if docview.Compare(anchor.Pos, caret) > 0 {
				target = anchor
				break
			}
		}
	} else {
		target = notes[len(notes)-1]
		for i := len(notes) - 1; i >= 0; i-- {
			if docview.Compare(notes[i].Pos, caret) < 0 {
				target = notes[i]
				break
			}
		}
	}
	v.editor.SetCaret(target.Pos, false)
	s.wordJumpNote(v, target)
}

func (s *Shell) wordParityMenu(c *ui.Context, bounds geom.Rect, item ribbon.Item) bool {
	switch item.Action {
	case "d:review-display":
		return s.wordReviewMenu(c, bounds, item.Label)
	case "d:chinese:ruby":
		var menu []widget.MenuItem
		for _, action := range []string{"ruby", "enclose", "combine"} {
			menu = append(menu, widget.MenuItem{Label: wordChineseActions()[action], Run: func() {
				s.run(c, "d:chinese:"+action)
			}})
		}
		widget.OpenMenu(c, item.Label, menu, geom.Pt(bounds.X, bounds.Bottom()+3))
		return true
	default:
		return false
	}
}

func (s *Shell) drawWordParityDialog(c *ui.Context, v *wordDocument) {
	if v.parityDialog == "" {
		return
	}
	security := v.parityDialog == "d:macro-security"
	title := i18n.T("doc.parity.addins")
	if security {
		title = i18n.T("doc.parity.macroSecurity")
	}
	open := true
	widget.Dialog(c, &widget.DialogSpec{
		Title: title, Width: 430, Centered: true, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if security {
					if !s.MacrosAllowed() {
						ui.Text(c, i18n.T("macro.policyBlocked"))
						return
					}
					disabled := s.macros.disabled
					ui.Checkbox(c, i18n.T("doc.parity.disableMacros"), &disabled)
					if disabled != s.macros.disabled {
						s.SetMacrosDisabled(disabled)
					}
					return
				}
				s.drawWordAddins(c)
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &open)
	if !open {
		v.parityDialog = ""
	}
}

func (s *Shell) drawWordAddins(c *ui.Context) {
	if s.st.Policy().DisablePlugins {
		ui.Text(c, i18n.T("policy.locked"))
		return
	}
	empty := true
	for _, addin := range s.plugins.items {
		for _, button := range addin.Buttons {
			if !button.AppliesTo(kind.DOC) {
				continue
			}
			empty = false
			if ui.Button(c, button.Label(i18n.Locale())).Clicked() {
				s.runPlugin(addin.ID + "/" + button.ID)
			}
		}
	}
	if empty {
		ui.Text(c, i18n.T("doc.parity.noAddins"))
	}
}
