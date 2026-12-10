package engine_test

import (
	"bytes"
	"crypto"
	"crypto/x509"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"software.sslmate.com/src/go-pkcs12"

	"onepage-office/internal/core/pdf/engine"
)

func TestSignPdfVerifies(t *testing.T) {
	ctx := t.Context()
	cert, ca, key := testSignCert(t, "GoOffice PAdES Test")
	pfx, err := pkcs12.Modern.Encode(key, cert, []*x509.Certificate{ca}, "signing-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.DecodeSigningIdentity(pfx, "wrong"); err == nil {
		t.Fatal("PFX accepted the wrong password")
	}
	identity, err := engine.DecodeSigningIdentity(pfx, "signing-password")
	if err != nil {
		t.Fatal(err)
	}
	// Native certificate providers expose the signing method without exporting the key.
	identity.Key = struct{ crypto.Signer }{identity.Key}
	source := signedTestPDF(t, cert, ca, key)
	doc, err := testEngine.OpenBytes(ctx, source, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	signed, err := engine.SignPDF(ctx, doc, identity, engine.SignatureOptions{Page: 0, Visible: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(signed, source) {
		t.Fatal("signing must preserve the existing revision")
	}
	reopened, err := testEngine.OpenBytes(ctx, signed, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	results, err := engine.VerifySignatures(ctx, reopened, roots)
	if err != nil || len(results) != 2 {
		t.Fatalf("results = %+v, %v", results, err)
	}
	for _, result := range results {
		if result.Details.SubFilter == "ETSI.CAdES.detached" && result.DocModified == model.False &&
			result.Reason == model.SignatureReasonCertRevocationUnknown && result.SigningTime() != "" &&
			len(result.Details.Signers) == 1 && result.Details.Signers[0].Evidence.ProfileValidated == model.True && result.Details.Signers[0].Evidence.SignatureAuthenticated == model.True && strings.Contains(result.Details.Signers[0].Certificate.Subject, cert.Subject.CommonName) {
			return
		}
		t.Logf("signature evidence: %+v", result)
	}
	t.Fatal("latest revision has no verifiable PAdES signature")
}

func TestPdfCompareText(t *testing.T) {
	ctx := t.Context()
	left, err := testEngine.Open(ctx, fixture("simple"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer left.Close()
	right, err := testEngine.Open(ctx, fixture("cjk"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer right.Close()
	changed, err := engine.ComparePDFPage(ctx, left, right, 0)
	if err != nil || changed.LeftText == changed.RightText || changed.ChangedPixels == 0 || changed.LeftImage == nil || changed.RightImage == nil {
		t.Fatalf("changed page = %+v, %v", changed, err)
	}
	identical, err := engine.ComparePDFPage(ctx, left, left, 0)
	if err != nil || identical.LeftText != identical.RightText || identical.ChangedPixels != 0 {
		t.Fatalf("identical page = %+v, %v", identical, err)
	}
}
