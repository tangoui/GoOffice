// Package legacycrypto implements password-based decryption for binary Office
// files using the algorithms specified by MS-OFFCRYPTO.
package legacycrypto

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf16"
)

var (
	ErrPasswordRequired = errors.New("document requires a password")
	ErrWrongPassword    = errors.New("incorrect document password")
	ErrEncryption       = errors.New("unsupported document encryption")
)

type RC4 struct {
	key func(uint32) []byte
}

// NewRC4 verifies the user password with a Binary RC4 or RC4 CryptoAPI header.
// header starts with the four-byte encryption version.
func NewRC4(header []byte, password string) (*RC4, error) {
	if len(header) < 4 {
		return nil, fmt.Errorf("%w: missing version", ErrEncryption)
	}
	if password == "" {
		return nil, ErrPasswordRequired
	}
	units := utf16.Encode([]rune(password))
	secret := make([]byte, min(len(units), 255)*2)
	for i := 0; i < len(secret)/2; i++ {
		binary.LittleEndian.PutUint16(secret[i*2:], units[i])
	}
	major, minor := binary.LittleEndian.Uint16(header), binary.LittleEndian.Uint16(header[2:])
	if major == 1 && minor == 1 && len(header) >= 52 {
		h0 := md5.Sum(secret)
		var block [21]byte
		copy(block[:5], h0[:5])
		copy(block[5:], header[4:20])
		h1 := md5.Sum(bytes.Repeat(block[:], 16))
		r := &RC4{key: func(index uint32) []byte {
			var in [9]byte
			copy(in[:5], h1[:5])
			binary.LittleEndian.PutUint32(in[5:], index)
			h := md5.Sum(in[:])
			return h[:]
		}}
		return r.verify(header[20:52], func(p []byte) []byte {
			h := md5.Sum(p)
			return h[:]
		})
	}
	if minor != 2 || major < 2 || major > 4 || len(header) < 12 {
		return nil, fmt.Errorf("%w: version %d.%d", ErrEncryption, major, minor)
	}
	n := uint64(binary.LittleEndian.Uint32(header[8:]))
	if n < 32 || 12+n+60 > uint64(len(header)) {
		return nil, fmt.Errorf("%w: damaged CryptoAPI header", ErrEncryption)
	}
	info, verifier := header[12:12+n], header[12+n:]
	alg, hash := binary.LittleEndian.Uint32(info[8:]), binary.LittleEndian.Uint32(info[12:])
	keyBits := binary.LittleEndian.Uint32(info[16:])
	if keyBits == 0 {
		keyBits = 40
	}
	if (alg != 0x6801 && alg != 0) || (hash != 0x8004 && hash != 0) || keyBits < 40 || keyBits > 128 || keyBits%8 != 0 ||
		binary.LittleEndian.Uint32(verifier) != 16 || binary.LittleEndian.Uint32(verifier[36:]) != 20 {
		return nil, fmt.Errorf("%w: invalid CryptoAPI algorithms", ErrEncryption)
	}
	h0 := sha1.Sum(append(bytes.Clone(verifier[4:20]), secret...))
	r := &RC4{key: func(index uint32) []byte {
		var in [24]byte
		copy(in[:20], h0[:])
		binary.LittleEndian.PutUint32(in[20:], index)
		h := sha1.Sum(in[:])
		if keyBits == 40 {
			clear(h[5:16])
			return h[:16]
		}
		return h[:keyBits/8]
	}}
	check := append(bytes.Clone(verifier[20:36]), verifier[40:60]...)
	return r.verify(check, func(p []byte) []byte {
		h := sha1.Sum(p)
		return h[:]
	})
}

func (r *RC4) verify(encrypted []byte, hash func([]byte) []byte) (*RC4, error) {
	check := bytes.Clone(encrypted)
	if err := r.Transform(check, 0, len(check)); err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(hash(check[:16]), check[16:]) != 1 {
		return nil, ErrWrongPassword
	}
	return r, nil
}

// Transform decrypts bytes starting at an absolute stream offset. Each block
// begins with a fresh cipher keyed with that block number.
func (r *RC4) Transform(data []byte, offset, blockSize int) error {
	var skip [1024]byte
	for len(data) > 0 {
		cipher, err := rc4.NewCipher(r.key(uint32(offset / blockSize)))
		if err != nil {
			return err
		}
		within := offset % blockSize
		for pending := within; pending > 0; {
			n := min(pending, len(skip))
			cipher.XORKeyStream(skip[:n], skip[:n])
			pending -= n
		}
		n := min(len(data), blockSize-within)
		cipher.XORKeyStream(data[:n], data[:n])
		offset += n
		data = data[n:]
	}
	return nil
}
