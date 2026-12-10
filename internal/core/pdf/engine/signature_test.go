package engine_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"onepage-office/internal/core/pdf/engine"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/pkcs7"
)

func TestVerifySignature(t *testing.T) {
	name := "GoOffice Test Signer"
	cert, ca, key := testSignCert(t, name)
	data := signedTestPDF(t, cert, ca, key)

	doc, err := testEngine.OpenBytes(t.Context(), data, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	results, err := engine.VerifySignatures(t.Context(), doc, roots)
	if err != nil || len(results) != 1 {
		t.Fatalf("signature results = %+v, %v", results, err)
	}
	if r := results[0]; r.Reason != model.SignatureReasonCertRevocationUnknown || r.SigningTime() == "" ||
		len(r.Details.Signers) != 1 || !strings.Contains(r.Details.Signers[0].Certificate.Subject, name) {
		t.Fatalf("trusted signature = %+v", r)
	}
	trustedPath := results[0].Details.Signers[0].CertificatePathStatus
	results, err = engine.VerifySignatures(t.Context(), doc, x509.NewCertPool())
	if err != nil || len(results) != 1 || results[0].Details.Signers[0].CertificatePathStatus == trustedPath {
		t.Fatalf("untrusted signature results = %+v, %v", results, err)
	}
	if _, err := doc.AddAnnot(t.Context(), 0, engine.Annot{Type: "note", Rect: region(20, 20, 42, 42)}); err != nil {
		t.Fatal(err)
	}
	results, err = engine.VerifySignatures(t.Context(), doc, roots)
	if err != nil || len(results) != 1 || results[0].DocModified != model.True {
		t.Fatalf("results after edit = %+v, %v", results, err)
	}
}

func testSignCert(t *testing.T, name string) (cert, ca *x509.Certificate, key *ecdsa.PrivateKey) {
	t.Helper()
	makeKey := func() *ecdsa.PrivateKey {
		t.Helper()
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	makeCert := func(template, parent *x509.Certificate, pub, signingKey *ecdsa.PrivateKey) *x509.Certificate {
		t.Helper()
		der, err := x509.CreateCertificate(rand.Reader, template, parent, pub.Public(), signingKey)
		if err != nil {
			t.Fatal(err)
		}
		c, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	now := time.Now()
	rootTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "GoOffice Test CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(2 * time.Hour),
		BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign,
	}
	rootKey := makeKey()
	ca = makeCert(rootTemplate, rootTemplate, rootKey, rootKey)
	key = makeKey()
	cert = makeCert(&x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: name},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
	}, ca, key, rootKey)
	return cert, ca, key
}

func signedTestPDF(t *testing.T, cert, ca *x509.Certificate, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	const rangePlaceholder = "0000000000 0000000000 0000000000 0000000000"
	const content = "q Q\n"
	const signatureSize = 8192
	signedAt := time.Now().UTC().Format("20060102150405")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [5 0 R] /SigFlags 3 >> >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /Resources << >> /MediaBox [0 0 200 200] /Contents 4 0 R /Annots [5 0 R] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
		"<< /Type /Annot /Subtype /Widget /FT /Sig /Rect [0 0 0 0] /P 3 0 R /T (Signature1) /V 6 0 R >>",
		fmt.Sprintf("<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /M (D:%sZ) /ByteRange [%s] /Contents <%s> >>",
			signedAt, rangePlaceholder, strings.Repeat("0", signatureSize*2)),
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.7\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	off := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, off)
	data := pdf.Bytes()
	start := bytes.Index(data, []byte("/Contents <")) + len("/Contents ")
	end := start + 2*signatureSize + 2
	rangeStart := bytes.Index(data, []byte(rangePlaceholder))
	copy(data[rangeStart:], fmt.Sprintf("%010d %010d %010d %010d", 0, start, end, len(data)-end))
	hash := sha256.New()
	hash.Write(data[:start])
	hash.Write(data[end:])
	sig, err := pkcs7.NewSignedData()
	if err != nil {
		t.Fatal(err)
	}
	if err := sig.AddSignerChain(cert, key, hash.Sum(nil), pkcs7.OIDDigestAlgorithmSHA256, []*x509.Certificate{ca}, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	cms, err := sig.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if len(cms) > signatureSize {
		t.Fatal("signature too large")
	}
	hex.Encode(data[start+1:end-1], cms)
	return data
}
