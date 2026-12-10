package engine_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestPrivacyRemovesHiddenLayer(t *testing.T) {
	const stream = "BT /F1 14 Tf 20 170 Td (PUBLIC) Tj ET\n/OC /L1 BDC\nBT /F1 14 Tf 20 140 Td (HIDDEN LAYER) Tj ET\nEMC\n/OC /L2 BDC\nBT /F1 14 Tf 20 90 Td (VISIBLE LAYER) Tj ET\nEMC\n"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /OCProperties << /OCGs [6 0 R 7 0 R] /D << /Name (Default) /BaseState /ON /OFF [6 0 R] >> >> >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /Font << /F1 4 0 R >> /Properties << /L1 6 0 R /L2 7 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
		"<< /Type /OCG /Name (Secret) >>",
		"<< /Type /OCG /Name (Visible) >>",
	}
	var source bytes.Buffer
	source.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = source.Len()
		fmt.Fprintf(&source, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := source.Len()
	fmt.Fprintf(&source, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&source, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&source, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	doc, err := testEngine.OpenBytes(t.Context(), source.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	out, err := engine.CleanPrivacy(t.Context(), doc, engine.PrivacyOptions{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	clean, err := testEngine.OpenBytes(t.Context(), out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer clean.Close()
	page, err := clean.Text(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(page.Runes); strings.Contains(text, "HIDDEN LAYER") || !strings.Contains(text, "VISIBLE LAYER") {
		t.Fatalf("text after removing hidden layers = %q", text)
	}
}
