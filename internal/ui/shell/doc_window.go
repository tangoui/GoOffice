package shell

import (
	"slices"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
)

func (s *Shell) registerWordWindows(add func(command.Command)) {
	add(command.Command{ID: "d:new-window", Label: i18n.T("slides.parity.newWindow"), Enabled: func() bool {
		return s.wordReady() && s.pptWindows.open != nil
	}, Run: func(string) { s.pptWindows.open(s.ws.Active()) }})
	add(command.Command{ID: "d:arrange-windows", Label: i18n.T("slides.parity.arrangeWindows"), Enabled: func() bool {
		return s.wordReady() && s.pptWindows.arrange != nil && s.ws.Active().ViewCount() > 1
	}, Run: func(string) { s.pptWindows.arrange(s.ws.Active()) }})
	s.registerWordSideBySide(add)
}

func (s *Shell) shareWordWindow(doc *workspace.Doc) bool {
	shared, ok := doc.Payload.(*wordDocument)
	if !ok || shared.editor == nil || !s.ws.Share(doc) {
		return false
	}
	if s.wordWindowViews == nil {
		s.wordWindowViews = make(map[*workspace.Doc]*wordDocument)
	}
	s.wordWindowViews[doc] = &wordDocument{editor: shared.editor, review: wordReviewState{mode: shared.review.mode},
		wordViewFlags: wordViewFlags{tableGuides: true, noteSeparator: true}}
	return true
}

func (s *Shell) releaseWordWindow(doc *workspace.Doc) {
	if view := s.wordWindowViews[doc]; view != nil {
		view.speech.stop()
		view.translation.stop()
		delete(s.wordWindowViews, doc)
	}
	if _, ok := doc.Payload.(*wordDocument); ok && doc.ViewCount() == 0 {
		releaseWriterResources(doc)
	}
}

func (s *Shell) refreshOtherWordWindows(doc *workspace.Doc) {
	group := s.pptWindows.group
	if group == nil || doc.ViewCount() < 2 {
		return
	}
	for _, window := range group.shells {
		if window != s && window.pdf.post != nil && slices.Contains(window.ws.Docs(), doc) {
			window.pdf.post(func() {})
		}
	}
}
