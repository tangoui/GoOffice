package legacycrypto

import (
	"math/bits"
	"unicode/utf16"
)

var xorPad = [...]byte{0xbb, 0xff, 0xff, 0xba, 0xff, 0xff, 0xb9, 0x80, 0, 0xbe, 0x0f, 0, 0xbf, 0x0f, 0}
var xorInitial = [...]uint16{0xe1f0, 0x1d0f, 0xcc9c, 0x84c0, 0x110c, 0x0e10, 0xf1ce, 0x313e, 0x1872, 0xe139,
	0xd40f, 0x84f9, 0x280c, 0xa96a, 0x4ec3}
var xorMatrix = [...]uint16{
	0xaefc, 0x4dd9, 0x9bb2, 0x2745, 0x4e8a, 0x9d14, 0x2a09,
	0x7b61, 0xf6c2, 0xfda5, 0xeb6b, 0xc6f7, 0x9dcf, 0x2bbf,
	0x4563, 0x8ac6, 0x05ad, 0x0b5a, 0x16b4, 0x2d68, 0x5ad0,
	0x0375, 0x06ea, 0x0dd4, 0x1ba8, 0x3750, 0x6ea0, 0xdd40,
	0xd849, 0xa0b3, 0x5147, 0xa28e, 0x553d, 0xaa7a, 0x44d5,
	0x6f45, 0xde8a, 0xad35, 0x4a4b, 0x9496, 0x390d, 0x721a,
	0xeb23, 0xc667, 0x9cef, 0x29ff, 0x53fe, 0xa7fc, 0x5fd9,
	0x47d3, 0x8fa6, 0x0f6d, 0x1eda, 0x3db4, 0x7b68, 0xf6d0,
	0xb861, 0x60e3, 0xc1c6, 0x93ad, 0x377b, 0x6ef6, 0xddec,
	0x45a0, 0x8b40, 0x06a1, 0x0d42, 0x1a84, 0x3508, 0x6a10,
	0xaa51, 0x4483, 0x8906, 0x022d, 0x045a, 0x08b4, 0x1168,
	0x76b4, 0xed68, 0xcaf1, 0x85c3, 0x1ba7, 0x374e, 0x6e9c,
	0x3730, 0x6e60, 0xdcc0, 0xa9a1, 0x4363, 0x86c6, 0x1dad,
	0x3331, 0x6662, 0xccc4, 0x89a9, 0x0373, 0x06e6, 0x0dcc,
	0x1021, 0x2042, 0x4084, 0x8108, 0x1231, 0x2462, 0x48c4,
}

type XOR [16]byte

func passwordBytes(password string) []byte {
	units := utf16.Encode([]rune(password))
	out := make([]byte, min(15, len(units)))
	for i := range out {
		out[i] = byte(units[i])
		if out[i] == 0 {
			out[i] = byte(units[i] >> 8)
		}
	}
	return out
}

func xorKey(password []byte) (uint16, uint16) {
	key, pos := xorInitial[len(password)-1], len(xorMatrix)-1
	var verifier uint16
	rotate := func() { verifier = (verifier<<1)&0x7fff | verifier>>14 }
	for i := len(password) - 1; i >= 0; i-- {
		rotate()
		verifier ^= uint16(password[i])
		value := password[i]
		for range 7 {
			if value&0x40 != 0 {
				key ^= xorMatrix[pos]
			}
			value <<= 1
			pos--
		}
	}
	rotate()
	return key, verifier ^ uint16(len(password)) ^ 0xce4b
}

func xorArray(password []byte, key uint16) XOR {
	var array XOR
	copy(array[:], password)
	copy(array[len(password):], xorPad[:])
	for i, b := range array {
		array[i] = bits.RotateLeft8(b^byte(key>>((i%2)*8)), -1)
	}
	return array
}

// NewXORWord accepts both Unicode byte folding and the document code page.
func NewXORWord(password string, ansi []byte, key uint32) (XOR, error) {
	if password == "" {
		return XOR{}, ErrPasswordRequired
	}
	for _, candidate := range [][]byte{passwordBytes(password), ansi[:min(len(ansi), 15)]} {
		if len(candidate) == 0 {
			continue
		}
		high, low := xorKey(candidate)
		if key == uint32(high)<<16|uint32(low) {
			return xorArray(candidate, high), nil
		}
	}
	return XOR{}, ErrWrongPassword
}

func (x XOR) TransformWord(data []byte, offset int) {
	for i, b := range data {
		if next := b ^ x[(offset+i)%16]; b != 0 && next != 0 {
			data[i] = next
		}
	}
}

// NewXORExcel verifies a BIFF8 FilePass XOR header.
func NewXORExcel(password string, ansi []byte, key, verifier uint16) (XOR, error) {
	if password == "" {
		return XOR{}, ErrPasswordRequired
	}
	for _, candidate := range [][]byte{ansi[:min(len(ansi), 15)], passwordBytes(password)} {
		if len(candidate) == 0 {
			continue
		}
		high, low := xorKey(candidate)
		if key == high && verifier == low {
			return xorArray(candidate, high), nil
		}
	}
	return XOR{}, ErrWrongPassword
}

func (x XOR) TransformExcel(data []byte, index int) {
	for i, b := range data {
		data[i] = bits.RotateLeft8(b^x[(index+i)%16], -5)
	}
}
