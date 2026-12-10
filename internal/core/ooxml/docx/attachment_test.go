package docx

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestEmbeddedAttachmentRoundTrip(t *testing.T) {
	d := New()
	payload := []byte{1, 2, 0, 3, 4}
	file, err := d.AddAttachment("Data/附件.dat", payload)
	if err != nil {
		t.Fatal(err)
	}
	d.InsertParagraph(0, &Paragraph{Inlines: []Inline{file}})
	name := filepath.Join(t.TempDir(), "attachment.docx")
	if err := d.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	items := reopened.Attachments()
	if len(items) != 1 || items[0].Name != "附件.dat" {
		t.Fatalf("reopened attachments = %+v", items)
	}
	got, err := reopened.AttachmentData(items[0])
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("attachment contents %v, error %v", got, err)
	}
}
