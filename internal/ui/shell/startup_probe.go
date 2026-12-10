package shell

import (
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/perftrace"
)

func (s *Shell) BindStartupObserver(observe perftrace.Observer) {
	s.frameObserve, s.pdf.observe = observe, observe
}

// StartupContentReady reports model readiness for the current native frame.
// PDF readiness includes the rendered first-page image.
func (s *Shell) StartupContentReady(path string) bool {
	tab := s.ws.Active()
	if path == "" {
		return tab.Kind == kind.Home
	}
	if tab.Path != path || tab.Payload == nil {
		return false
	}
	if v := s.activePDF(); v != nil {
		return s.pdfImage(v, 0) != nil
	}
	if v := s.activeDocument(); v != nil {
		return len(v.pages()) > 0
	}
	return true
}
