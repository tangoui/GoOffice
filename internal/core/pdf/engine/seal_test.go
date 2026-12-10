package engine_test

import (
	"bytes"
	"crypto/x509"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFElectronicSealImageAndSignatureRoundTrip(t *testing.T) {
	ctx := t.Context()
	base := open(t, "simple")
	cert, ca, key := testSignCert(t, "Local seal")
	img := image.NewNRGBA(image.Rect(0, 0, 56, 40))
	for y := range 40 {
		for x := range 56 {
			img.SetNRGBA(x, y, color.NRGBA{R: 225, G: 12, B: 24, A: 255})
		}
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	identity := engine.SigningIdentity{Certificate: cert, Chain: []*x509.Certificate{ca}, Key: key}
	signed, err := engine.SignPDF(ctx, base, identity, engine.SignatureOptions{Page: 0, SealImage: pngData.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := engine.OpenDerived(ctx, base, signed)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	path := filepath.Join(t.TempDir(), "seal.pdf")
	if err := doc.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	results, err := engine.VerifySignatures(ctx, reopened, roots)
	if err != nil || len(results) != 1 || !engine.IsElectronicSeal(results[0]) ||
		results[0].DocModified != model.False || len(results[0].Details.Signers) != 1 ||
		results[0].Details.Signers[0].Evidence.SignatureAuthenticated != model.True {
		t.Fatalf("seal verification = %+v (%v)", results, err)
	}
	render, err := reopened.Render(ctx, 0, 1, engine.RenderOpt{Annotations: true})
	if err != nil {
		t.Fatal(err)
	}
	w, h := reopened.PageSize(0)
	r, g, _, _ := render.At(int(w*.9-40), int(h*.9-28)).RGBA()
	if r < 50000 || g > 10000 {
		t.Fatal("the imported image did not render inside the signed widget")
	}
}
