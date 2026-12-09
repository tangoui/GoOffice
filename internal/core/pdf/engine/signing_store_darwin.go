package engine

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type macSigningStore struct {
	cfDictionary                                                func(uintptr, *uintptr, *uintptr, int, uintptr, uintptr) uintptr
	cfArrayCount                                                func(uintptr) int
	cfArrayGet                                                  func(uintptr, int) uintptr
	cfDataCreate                                                func(uintptr, *byte, int) uintptr
	cfDataLen                                                   func(uintptr) int
	cfDataBytes                                                 func(uintptr) *byte
	cfRelease                                                   func(uintptr)
	copyIdentities                                              func(uintptr, *uintptr) int32
	copyCertificate                                             func(uintptr, *uintptr) int32
	copyKey                                                     func(uintptr, *uintptr) int32
	certificateData                                             func(uintptr) uintptr
	sign                                                        func(uintptr, uintptr, uintptr, *uintptr) uintptr
	class, identity, matchLimit, matchAll, returnRef, trueValue uintptr
	keyCallbacks, valueCallbacks, rsaSHA256, ecdsaSHA256        uintptr
	createPolicy                                                func() uintptr
	createTrust                                                 func(uintptr, uintptr, *uintptr) int32
	fetchNetwork                                                func(uintptr, bool) int32
	evaluateTrust                                               func(uintptr, *uintptr) bool
	copyTrustChain                                              func(uintptr) uintptr
}

var loadMacSigningStore = sync.OnceValues(func() (store *macSigningStore, err error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	sec, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	// Keep the frameworks loaded while signing identities are in use.
	defer func() {
		if failed := recover(); failed != nil {
			store, err = nil, fmt.Errorf("%w: %v", ErrSystemSigningUnavailable, failed)
		}
	}()
	m := new(macSigningStore)
	for _, binding := range []struct {
		lib  uintptr
		name string
		fn   any
	}{
		{cf, "CFDictionaryCreate", &m.cfDictionary}, {cf, "CFArrayGetCount", &m.cfArrayCount},
		{cf, "CFArrayGetValueAtIndex", &m.cfArrayGet}, {cf, "CFDataCreate", &m.cfDataCreate},
		{cf, "CFDataGetLength", &m.cfDataLen}, {cf, "CFDataGetBytePtr", &m.cfDataBytes},
		{cf, "CFRelease", &m.cfRelease}, {sec, "SecItemCopyMatching", &m.copyIdentities},
		{sec, "SecIdentityCopyCertificate", &m.copyCertificate}, {sec, "SecIdentityCopyPrivateKey", &m.copyKey},
		{sec, "SecCertificateCopyData", &m.certificateData}, {sec, "SecKeyCreateSignature", &m.sign},
		{sec, "SecPolicyCreateBasicX509", &m.createPolicy}, {sec, "SecTrustCreateWithCertificates", &m.createTrust},
		{sec, "SecTrustSetNetworkFetchAllowed", &m.fetchNetwork}, {sec, "SecTrustEvaluateWithError", &m.evaluateTrust},
		{sec, "SecTrustCopyCertificateChain", &m.copyTrustChain},
	} {
		purego.RegisterLibFunc(binding.fn, binding.lib, binding.name)
	}
	for _, constant := range []struct {
		lib  uintptr
		name string
		out  *uintptr
	}{
		{sec, "kSecClass", &m.class}, {sec, "kSecClassIdentity", &m.identity},
		{sec, "kSecMatchLimit", &m.matchLimit}, {sec, "kSecMatchLimitAll", &m.matchAll},
		{sec, "kSecReturnRef", &m.returnRef}, {cf, "kCFBooleanTrue", &m.trueValue},
		{sec, "kSecKeyAlgorithmRSASignatureDigestPKCS1v15SHA256", &m.rsaSHA256},
		{sec, "kSecKeyAlgorithmECDSASignatureDigestX962SHA256", &m.ecdsaSHA256},
	} {
		addr, err := purego.Dlsym(constant.lib, constant.name)
		if err != nil {
			return nil, err
		}
		// These exported constants are pointers stored in the data segment.
		*constant.out = readMacConstant(addr)
	}
	m.keyCallbacks, err = purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks")
	if err == nil {
		m.valueCallbacks, err = purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks")
	}
	return m, err
})

//go:nocheckptr
func readMacConstant(address uintptr) uintptr {
	return *(*uintptr)(unsafe.Add(unsafe.Pointer(nil), address))
}

func systemSigningIdentities(ctx context.Context) ([]SigningIdentity, error) {
	m, err := loadMacSigningStore()
	if err != nil {
		return nil, err
	}
	var out []SigningIdentity
	err = m.eachIdentity(func(_ uintptr, certRef uintptr, cert *x509.Certificate) bool {
		if ctx.Err() != nil {
			return false
		}
		if usableSigningCertificate(cert) {
			out = append(out, SigningIdentity{Certificate: cert, Chain: m.chain(certRef),
				Key: systemCertificateSigner{cert, func(hash []byte) ([]byte, error) { return m.signWith(cert, hash) }}})
		}
		return true
	})
	return out, errors.Join(err, ctx.Err())
}

func (m *macSigningStore) eachIdentity(fn func(uintptr, uintptr, *x509.Certificate) bool) error {
	keys := []uintptr{m.class, m.matchLimit, m.returnRef}
	values := []uintptr{m.identity, m.matchAll, m.trueValue}
	query := m.cfDictionary(0, &keys[0], &values[0], len(keys), m.keyCallbacks, m.valueCallbacks)
	if query == 0 {
		return ErrSystemSigningUnavailable
	}
	defer m.cfRelease(query)
	var list uintptr
	code := m.copyIdentities(query, &list)
	if code == -25300 { // errSecItemNotFound
		return nil
	}
	if code != 0 || list == 0 {
		return fmt.Errorf("pdf: keychain identity query returned %d", code)
	}
	defer m.cfRelease(list)
	for i, count := 0, m.cfArrayCount(list); i < count; i++ {
		item := m.cfArrayGet(list, i)
		var certificate uintptr
		if m.copyCertificate(item, &certificate) != 0 || certificate == 0 {
			continue
		}
		cert, err := m.parseCertificate(certificate)
		next := err != nil || fn(item, certificate, cert)
		m.cfRelease(certificate)
		if !next {
			break
		}
	}
	return nil
}

func (m *macSigningStore) parseCertificate(ref uintptr) (*x509.Certificate, error) {
	data := m.certificateData(ref)
	if data == 0 {
		return nil, errors.New("pdf: system certificate has no data")
	}
	defer m.cfRelease(data)
	return x509.ParseCertificate(bytes.Clone(unsafe.Slice(m.cfDataBytes(data), m.cfDataLen(data))))
}

func (m *macSigningStore) chain(ref uintptr) []*x509.Certificate {
	policy := m.createPolicy()
	if policy == 0 {
		return nil
	}
	defer m.cfRelease(policy)
	var trust uintptr
	if m.createTrust(ref, policy, &trust) != 0 || trust == 0 {
		return nil
	}
	defer m.cfRelease(trust)
	if m.fetchNetwork(trust, false) != 0 {
		return nil
	}
	m.evaluateTrust(trust, nil)
	list := m.copyTrustChain(trust)
	if list == 0 {
		return nil
	}
	defer m.cfRelease(list)
	var out []*x509.Certificate
	for i, count := 1, m.cfArrayCount(list); i < count; i++ {
		if cert, err := m.parseCertificate(m.cfArrayGet(list, i)); err == nil {
			out = append(out, cert)
		}
	}
	return out
}

func (m *macSigningStore) signWith(cert *x509.Certificate, hash []byte) ([]byte, error) {
	var out []byte
	signErr := errors.New("pdf: signing certificate is no longer in the keychain")
	err := m.eachIdentity(func(item, _ uintptr, found *x509.Certificate) bool {
		if !bytes.Equal(cert.Raw, found.Raw) {
			return true
		}
		out, signErr = m.signIdentity(item, cert, hash)
		return false
	})
	return out, errors.Join(err, signErr)
}

func (m *macSigningStore) signIdentity(item uintptr, cert *x509.Certificate, hash []byte) ([]byte, error) {
	var key uintptr
	if code := m.copyKey(item, &key); code != 0 || key == 0 {
		return nil, fmt.Errorf("pdf: keychain private key lookup returned %d", code)
	}
	defer m.cfRelease(key)
	data := m.cfDataCreate(0, &hash[0], len(hash))
	if data == 0 {
		return nil, errors.New("pdf: could not prepare digest for keychain signing")
	}
	defer m.cfRelease(data)
	algorithm := m.ecdsaSHA256
	if _, ok := cert.PublicKey.(*rsa.PublicKey); ok {
		algorithm = m.rsaSHA256
	}
	out := m.sign(key, algorithm, data, nil)
	if out == 0 {
		return nil, errors.New("pdf: keychain signing failed")
	}
	defer m.cfRelease(out)
	return bytes.Clone(unsafe.Slice(m.cfDataBytes(out), m.cfDataLen(out))), nil
}
