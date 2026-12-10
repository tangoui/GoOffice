package pptx

import (
	"bytes"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestAttachmentRoundTrip(t *testing.T) {
	p := New()
	payload := bytes.Repeat([]byte("attachment\x00"), 500)
	frame, err := p.Slides[0].AddAttachment("附件.txt", payload, dml.Xfrm{ExtCX: 2200000, ExtCY: 1100000})
	if err != nil {
		t.Fatal(err)
	}
	copied := *frame
	target := New()
	if err := target.Slides[0].ImportShapeLinks(p.Slides[0], []Shape{&copied}); err != nil {
		t.Fatal(err)
	}
	target.Slides[0].AddShape(&copied)
	for _, deck := range []*Presentation{p, target} {
		file := filepath.Join(t.TempDir(), "attached.pptx")
		if err := deck.Save(t.Context(), file); err != nil {
			t.Fatal(err)
		}
		got, err := Open(t.Context(), file)
		if err != nil {
			t.Fatal(err)
		}
		slide := got.Slides[0]
		shapes := slide.Shapes
		attachment := shapes[len(shapes)-1].(*GraphicFrame)
		name, data, err := slide.AttachmentData(attachment)
		if err != nil || name != "附件.txt" || !bytes.Equal(data, payload) {
			t.Fatalf("attachment = %q, %d bytes, %v", name, len(data), err)
		}
		if icon, err := got.ImageData(slide, attachment.Attachment.IconID); err != nil || len(icon) == 0 {
			t.Fatalf("attachment preview = %d bytes, %v", len(icon), err)
		}
	}
}
