package shell

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestPPTRibbonAttachment(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	tab := s.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	dir := t.TempDir()
	name := "合同.txt"
	source := filepath.Join(dir, name)
	payload := []byte("file contents")
	if err := os.WriteFile(source, payload, 0600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "copy.txt")
	var launched string
	s.pptSave.attachments = pptAttachmentFiles{
		pick: func(string) (string, error) { return source, nil },
		save: func(got string) (string, error) {
			if got != name {
				t.Errorf("initial filename = %q", got)
			}
			return dest, nil
		},
		open: func(path string) error { launched = path; return nil },
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.insertObject"))
	if _, visible := d.A11yFind(a11y.RoleButton, i18n.T("slides.parity.attachment")); !visible {
		click(t, d, a11y.RoleButton, i18n.T("ribbonview.moreCommands"))
	}
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.attachment"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.insert.fileObject"))
	frame, ok := v.view().Shape(v.view().Selected[0]).(*pptx.GraphicFrame)
	if !ok || frame.Attachment == nil || frame.Attachment.Name != name || !tab.Dirty {
		t.Fatal("the attachment was not inserted")
	}
	node, ok := d.A11yFind(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea"))
	if !ok {
		t.Fatal("slide editing area not found")
	}
	b := node.Bounds
	r, scale := v.stageRect(geom.R(b.X, b.Y, b.W, b.H), tab.Zoom)
	at := pptScreen(v.view().Frame(frame.ID).Center(), r, scale)
	edit := func(key string) {
		t.Helper()
		d.Inject(input.Pointer{Kind: input.Move, Pos: at})
		d.Inject(input.Pointer{Kind: input.Press, Pos: at, Button: input.ButtonLeft, Clicks: 2})
		d.Inject(input.Pointer{Kind: input.Release, Pos: at, Button: input.ButtonLeft, Clicks: 2})
		d.Settle()
		if dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR"); dir != "" {
			if err := d.SavePNG(filepath.Join(dir, "attachment.png")); err != nil {
				t.Fatal(err)
			}
		}
		click(t, d, a11y.RoleButton, i18n.T(key))
	}
	edit("word.save.saveAs")
	if data, err := os.ReadFile(dest); err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("exported attachment = %q, %v", data, err)
	}
	edit("slides.parity.openAttachment")
	if launched == "" || filepath.Base(launched) != name {
		t.Fatalf("open path = %q", launched)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(launched)) })
	if data, err := os.ReadFile(launched); err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("opened attachment = %q, %v", data, err)
	}
	deckPath := filepath.Join(dir, "object.pptx")
	if err := v.p.Save(t.Context(), deckPath); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), deckPath)
	if err != nil {
		t.Fatal(err)
	}
	slide := deck.Slides[0]
	shapes := slide.Shapes
	gotName, data, err := slide.AttachmentData(shapes[len(shapes)-1].(*pptx.GraphicFrame))
	if err != nil || gotName != name || !bytes.Equal(data, payload) {
		t.Fatalf("reopened attachment = %q, %q, %v", gotName, data, err)
	}
}
