package shell

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTReviewDeleteAllComments(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	for _, slide := range v.p.Slides {
		if err := slide.AddComment("Editor", "Comment", 10, 10, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.deleteComment"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.review.deleteSlide"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if pptHasComments([]*pptx.Slide{v.current()}) || !pptHasComments(v.p.Slides[1:]) {
		t.Fatal("comment deletion did not honor the selected slide scope")
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.deleteComment"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.review.deleteDeck"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	path := filepath.Join(t.TempDir(), "comments.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if pptHasComments(reopened.Slides) {
		t.Fatal("removed comments returned after reopening")
	}
}
