package engine

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/pkcs7"
)

type cmsContent struct {
	Type asn1.ObjectIdentifier
	Data asn1.RawValue `asn1:"optional"`
}

type cmsAttribute struct {
	Type  asn1.ObjectIdentifier
	Value []asn1.RawValue `asn1:"set"`
}

type cmsIssuer struct {
	Name   asn1.RawValue
	Serial *big.Int
}

type cmsSigner struct {
	Version    int
	Issuer     cmsIssuer
	Digest     pkix.AlgorithmIdentifier
	Attributes asn1.RawValue
	Algorithm  pkix.AlgorithmIdentifier
	Signature  []byte
}

type cmsSignedData struct {
	Version      int
	Digests      []pkix.AlgorithmIdentifier `asn1:"set"`
	Content      cmsContent
	Certificates asn1.RawValue
	Signers      []cmsSigner `asn1:"set"`
}

func cmsTag(tag int, data []byte) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: tag, IsCompound: true, Bytes: data}
}

// makePAdESCMS builds detached CMS with a signed ESS certificate binding.
// The signer may delegate to a hardware-backed key that never leaves its store.
func makePAdESCMS(identity SigningIdentity, digest []byte) ([]byte, error) {
	cert := identity.Certificate
	if !sameSigningKey(cert, identity.Key) {
		return nil, errors.New("pdf: private key does not match the signing certificate")
	}
	digestAlg := pkix.AlgorithmIdentifier{Algorithm: pkcs7.OIDDigestAlgorithmSHA256}
	var signAlg pkix.AlgorithmIdentifier
	switch cert.PublicKey.(type) {
	case *rsa.PublicKey:
		signAlg.Algorithm = pkcs7.OIDEncryptionAlgorithmRSASHA256
		signAlg.Parameters = asn1.NullRawValue
	case *ecdsa.PublicKey:
		signAlg.Algorithm = pkcs7.OIDDigestAlgorithmECDSASHA256
	default:
		return nil, errors.New("pdf: only RSA and ECDSA signing certificates are supported")
	}
	certHash := sha256.Sum256(cert.Raw)
	type essCertIDv2 struct{ Hash []byte }
	binding := struct{ Certificates []essCertIDv2 }{[]essCertIDv2{{certHash[:]}}}
	var attrs []cmsAttribute
	for _, a := range []struct {
		typ   asn1.ObjectIdentifier
		value any
	}{
		{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}, pkcs7.OIDData},
		{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}, digest},
		{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}, binding},
	} {
		der, err := asn1.Marshal(a.value)
		if err != nil {
			return nil, err
		}
		attrs = append(attrs, cmsAttribute{a.typ, []asn1.RawValue{{FullBytes: der}}})
	}
	der, err := asn1.MarshalWithParams(attrs, "set")
	if err != nil {
		return nil, err
	}
	var signedAttrs asn1.RawValue
	if _, err := asn1.Unmarshal(der, &signedAttrs); err != nil {
		return nil, err
	}
	attrHash := sha256.Sum256(der)
	signature, err := identity.Key.Sign(rand.Reader, attrHash[:], crypto.SHA256)
	if err != nil {
		return nil, err
	}
	certificates := [][]byte{cert.Raw}
	for _, parent := range identity.Chain {
		if parent != nil && !slices.ContainsFunc(certificates, func(der []byte) bool { return bytes.Equal(der, parent.Raw) }) {
			certificates = append(certificates, parent.Raw)
		}
	}
	slices.SortFunc(certificates, bytes.Compare)
	body, err := asn1.Marshal(cmsSignedData{
		Version:      1,
		Digests:      []pkix.AlgorithmIdentifier{digestAlg},
		Content:      cmsContent{Type: pkcs7.OIDData},
		Certificates: cmsTag(0, bytes.Join(certificates, nil)),
		Signers: []cmsSigner{{
			Version:    1,
			Issuer:     cmsIssuer{asn1.RawValue{FullBytes: cert.RawIssuer}, cert.SerialNumber},
			Digest:     digestAlg,
			Attributes: cmsTag(0, signedAttrs.Bytes),
			Algorithm:  signAlg,
			Signature:  signature,
		}},
	})
	if err != nil {
		return nil, err
	}
	return asn1.Marshal(cmsContent{Type: pkcs7.OIDSignedData, Data: cmsTag(0, body)})
}

func sameSigningKey(cert *x509.Certificate, key crypto.Signer) bool {
	certKey, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return false
	}
	signerKey, err := x509.MarshalPKIXPublicKey(key.Public())
	return err == nil && bytes.Equal(certKey, signerKey)
}
