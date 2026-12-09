package engine

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	certProp         = windows.NewLazySystemDLL("crypt32.dll").NewProc("CertGetCertificateContextProperty")
	ncrypt           = windows.NewLazySystemDLL("ncrypt.dll")
	ncryptSignHash   = ncrypt.NewProc("NCryptSignHash")
	ncryptFreeObject = ncrypt.NewProc("NCryptFreeObject")
)

func withPersonalCertificates(fn func(windows.Handle, *windows.CertContext) bool) error {
	store, err := windows.CertOpenSystemStore(0, windows.StringToUTF16Ptr("MY"))
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	var cc *windows.CertContext
	for {
		cc, err = windows.CertEnumCertificatesInStore(store, cc)
		if cc == nil {
			if errors.Is(err, windows.Errno(windows.CRYPT_E_NOT_FOUND)) {
				return nil
			}
			return err
		}
		if !fn(store, cc) {
			windows.CertFreeCertificateContext(cc)
			return nil
		}
	}
}

func systemSigningIdentities(ctx context.Context) ([]SigningIdentity, error) {
	const keyProviderInfo = 2
	var found []SigningIdentity
	err := withPersonalCertificates(func(store windows.Handle, cc *windows.CertContext) bool {
		if ctx.Err() != nil {
			return false
		}
		var size uint32
		hasProvider, _, _ := certProp.Call(uintptr(unsafe.Pointer(cc)), keyProviderInfo, 0, uintptr(unsafe.Pointer(&size)))
		if hasProvider == 0 {
			return true
		}
		cert, err := parseWindowsCertificate(cc)
		if err == nil && usableSigningCertificate(cert) {
			found = append(found, SigningIdentity{Certificate: cert, Chain: windowsCertificateChain(store, cc),
				Key: systemCertificateSigner{cert, func(hash []byte) ([]byte, error) { return signWindows(cert, hash) }}})
		}
		return true
	})
	return found, errors.Join(err, ctx.Err())
}

func parseWindowsCertificate(cc *windows.CertContext) (*x509.Certificate, error) {
	return x509.ParseCertificate(bytes.Clone(unsafe.Slice(cc.EncodedCert, cc.Length)))
}

func windowsCertificateChain(store windows.Handle, leaf *windows.CertContext) []*x509.Certificate {
	const offline = 0x4
	para := windows.CertChainPara{}
	para.Size = uint32(unsafe.Sizeof(para))
	var chain *windows.CertChainContext
	if windows.CertGetCertificateChain(0, leaf, nil, store, &para, offline, 0, &chain) != nil {
		return nil
	}
	defer windows.CertFreeCertificateChain(chain)
	if chain.ChainCount == 0 || *chain.Chains == nil {
		return nil
	}
	first := *chain.Chains
	var out []*x509.Certificate
	for i, e := range unsafe.Slice(first.Elements, first.NumElements) {
		if i == 0 {
			continue
		}
		if cert, err := parseWindowsCertificate(e.CertContext); err == nil {
			out = append(out, cert)
		}
	}
	return out
}

func signWindows(cert *x509.Certificate, hash []byte) ([]byte, error) {
	var out []byte
	signErr := errors.New("pdf: the signing certificate is no longer in the personal store")
	err := withPersonalCertificates(func(_ windows.Handle, cc *windows.CertContext) bool {
		if !bytes.Equal(unsafe.Slice(cc.EncodedCert, cc.Length), cert.Raw) {
			return true
		}
		var key windows.Handle
		var spec uint32
		var free bool
		flags := uint32(windows.CRYPT_ACQUIRE_PREFER_NCRYPT_KEY_FLAG | windows.CRYPT_ACQUIRE_COMPARE_KEY_FLAG)
		signErr = windows.CryptAcquireCertificatePrivateKey(cc, flags, nil, &key, &spec, &free)
		if signErr == nil {
			if spec == windows.CERT_NCRYPT_KEY_SPEC {
				if free {
					defer ncryptFreeObject.Call(uintptr(key))
				}
				out, signErr = signCNG(key, cert.PublicKey, hash)
			} else {
				out, signErr = signCryptoAPI(key, spec, free, hash)
			}
		}
		return false
	})
	return out, errors.Join(err, signErr)
}

func signCNG(key windows.Handle, public any, hash []byte) ([]byte, error) {
	var info uintptr
	var flags uintptr
	padding := struct{ Name *uint16 }{windows.StringToUTF16Ptr("SHA256")}
	if _, ok := public.(*rsa.PublicKey); ok {
		info, flags = uintptr(unsafe.Pointer(&padding)), 0x2 // NCRYPT_PAD_PKCS1_FLAG
	}
	var size uint32
	sign := func(buffer uintptr, length uint32) error {
		status, _, _ := ncryptSignHash.Call(uintptr(key), info, uintptr(unsafe.Pointer(&hash[0])), uintptr(len(hash)),
			buffer, uintptr(length), uintptr(unsafe.Pointer(&size)), flags)
		if status != 0 {
			return fmt.Errorf("pdf: NCryptSignHash: %w", windows.Errno(status))
		}
		return nil
	}
	if err := sign(0, 0); err != nil {
		return nil, err
	}
	if size == 0 || size > 65536 {
		return nil, errors.New("pdf: invalid system signature size")
	}
	result := make([]byte, size)
	if err := sign(uintptr(unsafe.Pointer(&result[0])), size); err != nil {
		return nil, err
	}
	result = result[:size]
	if _, ok := public.(*ecdsa.PublicKey); ok {
		if len(result)%2 != 0 {
			return nil, errors.New("pdf: invalid system ECDSA signature size")
		}
		half := len(result) / 2
		return asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(result[:half]), new(big.Int).SetBytes(result[half:])})
	}
	return result, nil
}

func signCryptoAPI(key windows.Handle, spec uint32, free bool, hash []byte) ([]byte, error) {
	api := windows.NewLazySystemDLL("advapi32.dll")
	if free {
		defer api.NewProc("CryptReleaseContext").Call(uintptr(key), 0)
	}
	call := func(name string, args ...uintptr) error {
		ok, _, err := api.NewProc(name).Call(args...)
		if ok == 0 {
			return fmt.Errorf("pdf: %s: %w", name, err)
		}
		return nil
	}
	var h windows.Handle
	if err := call("CryptCreateHash", uintptr(key), 0x800c, 0, 0, uintptr(unsafe.Pointer(&h))); err != nil {
		return nil, err
	}
	defer api.NewProc("CryptDestroyHash").Call(uintptr(h))
	if err := call("CryptSetHashParam", uintptr(h), 2, uintptr(unsafe.Pointer(&hash[0])), 0); err != nil {
		return nil, err
	}
	var size uint32
	sizePtr := uintptr(unsafe.Pointer(&size))
	if err := call("CryptSignHashW", uintptr(h), uintptr(spec), 0, 0, 0, sizePtr); err != nil {
		return nil, err
	}
	if size == 0 || size > 65536 {
		return nil, errors.New("pdf: invalid system signature size")
	}
	result := make([]byte, size)
	if err := call("CryptSignHashW", uintptr(h), uintptr(spec), 0, 0, uintptr(unsafe.Pointer(&result[0])), sizePtr); err != nil {
		return nil, err
	}
	result = result[:size]
	slices.Reverse(result)
	return result, nil
}
