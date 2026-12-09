package ofd

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/emmansun/gmsm/sm2"
	"github.com/emmansun/gmsm/sm3"
	"github.com/emmansun/gmsm/smx509"
)

func TestOfdSignatureIntegrity(t *testing.T) {
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &smx509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "GoOffice test signer"},
		NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2050, 1, 1, 0, 0, 0, 0, time.UTC),
		SignatureAlgorithm: smx509.SM2WithSM3,
	}
	cert, err := smx509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	pages := sm3.Sum([]byte(ofdPage))
	sigXML := fmt.Sprintf(`<ofd:Signature xmlns:ofd="%s"><ofd:SignedInfo><ofd:References CheckMethod="SM3"><ofd:Reference FileRef="/Doc_0/Pages/Page_0/Content.xml"><ofd:CheckValue>%s</ofd:CheckValue></ofd:Reference></ofd:References></ofd:SignedInfo><ofd:SignedValue>SignedValue.dat</ofd:SignedValue></ofd:Signature>`, Namespace, base64.StdEncoding.EncodeToString(pages[:]))
	hash := sm3.Sum([]byte(sigXML))
	tbs, err := asn1.Marshal(struct {
		Version  int
		Seal     asn1.RawValue
		Time     time.Time `asn1:"generalized"`
		Hash     asn1.BitString
		Property string `asn1:"ia5"`
	}{4, asn1.RawValue{Tag: asn1.TagSequence, IsCompound: true}, time.Now(), asn1.BitString{Bytes: hash[:], BitLength: 256}, "/Doc_0/Signs/Sign_0/Signature.xml"})
	if err != nil {
		t.Fatal(err)
	}
	value, err := sm2.SignASN1(rand.Reader, key, tbs, sm2.DefaultSM2SignerOpts)
	if err != nil {
		t.Fatal(err)
	}
	makeFile := func(page string, value []byte) []byte {
		t.Helper()
		signed, err := asn1.Marshal(struct {
			TBS       asn1.RawValue
			Cert      []byte
			Algorithm asn1.ObjectIdentifier
			Value     asn1.BitString
		}{asn1.RawValue{FullBytes: tbs}, cert, asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 501}, asn1.BitString{Bytes: value, BitLength: 8 * len(value)}})
		if err != nil {
			t.Fatal(err)
		}
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		for _, f := range []struct{ name, content string }{
			{"OFD.xml", strings.Replace(ofdRoot, "</ofd:DocBody>", "<ofd:Signatures>Doc_0/Signs/Signatures.xml</ofd:Signatures></ofd:DocBody>", 1)},
			{"Doc_0/Document.xml", ofdDocument}, {"Doc_0/PublicRes.xml", ofdRes}, {"Doc_0/Pages/Page_0/Content.xml", page},
			{"Doc_0/Signs/Signatures.xml", `<ofd:Signatures xmlns:ofd="` + Namespace + `"><ofd:Signature ID="8" BaseLoc="Sign_0/Signature.xml"/></ofd:Signatures>`},
			{"Doc_0/Signs/Sign_0/Signature.xml", sigXML}, {"Doc_0/Signs/Sign_0/SignedValue.dat", string(signed)},
		} {
			entry, err := z.Create(f.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = entry.Write([]byte(f.content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return data.Bytes()
	}
	changed := bytes.Clone(value)
	changed[len(changed)-1] ^= 1
	for _, item := range []struct {
		name, page string
		value      []byte
		want       SignatureStatus
	}{
		{"valid", ofdPage, value, SignatureValid},
		{"changed page", strings.Replace(ofdPage, "GoOffice", "Tampered", 1), value, SignatureInvalid},
		{"changed signature", ofdPage, changed, SignatureInvalid},
	} {
		t.Run(item.name, func(t *testing.T) {
			doc, err := Read(makeFile(item.page, item.value))
			if err != nil {
				t.Fatal(err)
			}
			sigs := doc.Signatures()
			if len(sigs) != 1 || sigs[0].Status != item.want {
				t.Fatalf("signatures = %+v, want %v", sigs, item.want)
			}
		})
	}
}
