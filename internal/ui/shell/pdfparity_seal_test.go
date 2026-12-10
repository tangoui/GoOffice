package shell

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/ui/a11y"
	"software.sslmate.com/src/go-pkcs12"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFParityElectronicSeal(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(6), Subject: pkix.Name{CommonName: "Local Test Seal"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pfx, err := pkcs12.Modern.Encode(key, cert, nil, "test-seal")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "seal.p12")
	if err := os.WriteFile(path, pfx, 0600); err != nil {
		t.Fatal(err)
	}
	im := image.NewNRGBA(image.Rect(0, 0, 80, 80))
	draw.Draw(im, image.Rect(7, 20, 73, 61), image.NewUniform(color.NRGBA{R: 196, G: 14, B: 22, A: 255}), image.Point{}, draw.Src)
	var raw bytes.Buffer
	if err := png.Encode(&raw, im); err != nil {
		t.Fatal(err)
	}
	s := openPDFParityFixture(t)
	s.pdf.pickImage = func() ([]byte, error) { return raw.Bytes(), nil }
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "保护")
	click(t, d, a11y.RoleButton, "电子印章")
	click(t, d, a11y.RoleButton, "选择印章图片")
	click(t, d, a11y.RoleTextbox, "证书文件")
	d.Type(path)
	click(t, d, a11y.RoleTextbox, "证书密码")
	d.Type("test-seal")
	click(t, d, a11y.RoleButton, "盖章并签署")
	v := s.activePDF()
	if v.advanced.certificate.open {
		t.Fatal("seal signing dialog did not close")
	}
	click(t, d, a11y.RoleButton, "验证签名")
	if v.advanced.verifyErr != "" || len(v.advanced.signatures) != 1 || !engine.IsElectronicSeal(v.advanced.signatures[0]) {
		t.Fatalf("verification = %+v, %q", v.advanced.signatures, v.advanced.verifyErr)
	}
	if dir := os.Getenv("ONEPAGE_PDF_RIBBON_CAPTURE"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := d.SavePNG(filepath.Join(dir, "14-seal.png")); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "signed.pdf")
	if err := v.Session.WriteCopy(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	e, err := compiledPDFEngine()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := e.Open(t.Context(), out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	results, err := engine.VerifySignatures(t.Context(), doc, roots)
	if err != nil || len(results) != 1 || !engine.IsElectronicSeal(results[0]) {
		t.Fatalf("reopened verification = %+v, %v", results, err)
	}
}
