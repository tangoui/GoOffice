package shell

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTCaptureEllipseDropdown(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	s.capture.source = func(context.Context, string) (image.Image, error) {
		result := image.NewRGBA(image.Rect(0, 0, 40, 30))
		draw.Draw(result, result.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		return result, nil
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("slides.dropdown.capture.menu"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.capture.ellipse"))
	click(t, d, a11y.RoleButton, i18n.T("capture.insert"))
	pic, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	if !ok {
		t.Fatal("cropped image was not inserted")
	}
	path := filepath.Join(t.TempDir(), "capture.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range reopened.Slides[v.index].Shapes {
		if p, ok := shape.(*pptx.Pic); ok && p.ID == pic.ID {
			return
		}
	}
	t.Fatal("cropped image did not round-trip")
}
