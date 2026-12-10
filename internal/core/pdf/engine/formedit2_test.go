package engine_test

import (
	"bytes"
	"crypto/x509"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"onepage-office/internal/core/pdf/engine"
)

func TestSignExistingAcroFormWidget(t *testing.T) {
	ctx := t.Context()
	base := open(t, "simple")
	area := engine.Rect{Min: engine.Point{X: 40, Y: 50}, Max: engine.Point{X: 190, Y: 90}}
	data, err := engine.AddPDFField(ctx, base, 0, area, engine.PDFFieldSpec{
		Name: "Approval", Kind: "signature", Style: engine.PDFFieldStyle{Font: "Helvetica", Size: 12},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := engine.OpenDerived(ctx, base, data)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	fields, err := engine.PDFFields(ctx, doc, 0)
	if err != nil || len(fields) != 1 || !fields[0].UnsignedSignature {
		t.Fatalf("unsigned widgets = %+v (%v)", fields, err)
	}
	cert, ca, key := testSignCert(t, "Form signature")
	signed, err := engine.SignPDF(ctx, doc, engine.SigningIdentity{
		Certificate: cert, Chain: []*x509.Certificate{ca}, Key: key,
	}, engine.SignatureOptions{Page: 0, FieldID: fields[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := engine.OpenDerived(ctx, base, signed)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	results, err := engine.VerifySignatures(ctx, reopened, roots)
	if err != nil || len(results) != 1 || results[0].Details.FieldName != "Approval" ||
		results[0].DocModified != model.False || len(results[0].Details.Signers) != 1 ||
		results[0].Details.Signers[0].Evidence.SignatureAuthenticated != model.True {
		t.Fatalf("signature = %+v (%v)", results, err)
	}
	fields, err = engine.PDFFields(ctx, reopened, 0)
	if err != nil || len(fields) != 1 || fields[0].UnsignedSignature || fields[0].Bounds != area {
		t.Fatalf("signed widgets = %+v (%v)", fields, err)
	}
}

func TestCreateAndStyleRotatedAcroForm(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "rotated")
	style := engine.PDFFieldStyle{Font: "Helvetica", Size: 12, Text: color.NRGBA{A: 255},
		Background: color.NRGBA{R: 230, G: 238, B: 250, A: 255}, Border: color.NRGBA{A: 255}, Width: 1}
	const page = 1
	for i, kind := range []string{"radio", "combo", "list", "button", "signature", "date"} {
		y := float64(30 + i*50)
		area := engine.Rect{Min: engine.Point{X: 40, Y: y}, Max: engine.Point{X: 200, Y: y + 38}}
		data, err := engine.AddPDFField(ctx, doc, page, area, engine.PDFFieldSpec{Kind: kind, Name: kind, Options: []string{"One", "Two"}, Style: style})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		d, err := engine.OpenDerived(ctx, doc, data)
		if err != nil {
			t.Fatal(err)
		}
		if i != 0 {
			doc.Close()
		}
		doc = d
	}
	defer func() { doc.Close() }()
	fields, err := engine.PDFFields(ctx, doc, page)
	if err != nil || len(fields) != 7 || fields[0].Bounds.Min.X != 40 || fields[6].Bounds.Min.Y != 280 {
		t.Fatalf("fields: %+v, %v", fields, err)
	}
	style.Size = 16
	style.Font = "Courier"
	style.Background.R = 200
	data, err := engine.EditPDFFieldStyle(ctx, doc, page, fields[6].ID, style)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := engine.OpenDerived(ctx, doc, data)
	if err != nil {
		t.Fatal(err)
	}
	defer edited.Close()
	form, err := engine.ReadFillableForm(ctx, edited)
	if err != nil || len(form.Forms) != 1 {
		t.Fatalf("form = %+v, %v", form, err)
	}
	f := form.Forms[0]
	if len(f.RadioButtonGroups) != 1 || len(f.ComboBoxes) != 1 || len(f.ListBoxes) != 1 || len(f.DateFields) != 1 {
		t.Fatalf("form fields = %+v", f)
	}
	f.RadioButtonGroups[0].Value = "Two"
	f.ComboBoxes[0].Value = "One"
	f.ListBoxes[0].Values = []string{"Two"}
	f.DateFields[0].Value = "2026-12-10"
	parsed, err := api.ReadContext(ctx, bytes.NewReader(data), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	parsed.PageCount = doc.PageCount()
	pageDict, _, _, err := parsed.PageDict(ctx, page+1, false)
	if err != nil {
		t.Fatal(err)
	}
	annots, _ := parsed.DereferenceArray(pageDict["Annots"])
	for _, a := range annots {
		d, _ := parsed.DereferenceDict(a)
		if d["FT"] != types.Name("Ch") {
			continue
		}
		ap, _ := parsed.DereferenceDict(d["AP"])
		stream, _, err := parsed.DereferenceStreamDict(ap["N"])
		if err != nil || stream == nil {
			ref := ap.IndirectRefEntry("N")
			entry, found := parsed.FindTableEntryForIndRef(ref)
			t.Fatalf("missing choice appearance: ref=%v entry=%+v found=%t err=%v", ref, entry, found, err)
		}
	}
	data, err = engine.FillPDFForm(ctx, edited, form)
	if err != nil {
		t.Fatal(err)
	}
	filled, err := engine.OpenDerived(ctx, doc, data)
	if err != nil {
		t.Fatal(err)
	}
	defer filled.Close()
	path := filepath.Join(t.TempDir(), "form.pdf")
	if err := filled.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	form, err = engine.ReadFillableForm(ctx, reopened)
	if err != nil || len(form.Forms) != 1 {
		t.Fatalf("reopened form = %+v, %v", form, err)
	}
	f = form.Forms[0]
	if f.RadioButtonGroups[0].Value != "Two" || f.ComboBoxes[0].Value != "One" ||
		len(f.ListBoxes[0].Values) != 1 || f.ListBoxes[0].Values[0] != "Two" || f.DateFields[0].Value != "2026-12-10" {
		t.Fatalf("reopened form = %+v, %v", form, err)
	}
	fields, err = engine.PDFFields(ctx, reopened, page)
	if err != nil || fields[6].Style.Font != "Courier" || fields[6].Style.Size != 16 || fields[6].Style.Background.R != 200 {
		t.Fatalf("reopened fields: %+v, %v", fields, err)
	}
	parsed, err = api.ReadContext(ctx, bytes.NewReader(data), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	dropdown, err := parsed.DereferenceDict(*types.NewIndirectRef(fields[2].ID, 0))
	if err != nil {
		t.Fatal(err)
	}
	ap, _ := parsed.DereferenceDict(dropdown["AP"])
	stream, _, err := parsed.DereferenceStreamDict(ap["N"])
	if err != nil || stream == nil {
		t.Fatalf("filled dropdown appearance = %v", err)
	}
	if err := stream.Decode(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(stream.Content, []byte("(One)")) {
		t.Fatalf("filled dropdown appearance content = %q", stream.Content)
	}
}
