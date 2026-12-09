package engine

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"io"
	"time"
)

var ErrSystemSigningUnavailable = errors.New("pdf: system signing store is unavailable")

type systemCertificateSigner struct {
	cert *x509.Certificate
	sign func([]byte) ([]byte, error)
}

func (s systemCertificateSigner) Public() crypto.PublicKey { return s.cert.PublicKey }

func (s systemCertificateSigner) Sign(_ io.Reader, hash []byte, opt crypto.SignerOpts) ([]byte, error) {
	if opt.HashFunc() != crypto.SHA256 || len(hash) != sha256.Size {
		return nil, errors.New("pdf: system signing requires a SHA-256 digest")
	}
	return s.sign(hash)
}

func usableSigningCertificate(cert *x509.Certificate) bool {
	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) ||
		cert.KeyUsage != 0 && cert.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0 {
		return false
	}
	switch cert.PublicKey.(type) {
	case *rsa.PublicKey, *ecdsa.PublicKey:
		return true
	}
	return false
}

// SystemSigningIdentities lists identities in the current user's system store.
// Its signers reacquire the private key at signing time and never export it.
func SystemSigningIdentities(ctx context.Context) ([]SigningIdentity, error) {
	return systemSigningIdentities(ctx)
}
