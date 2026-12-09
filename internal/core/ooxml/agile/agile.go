// Package agile reads and writes ECMA-376 password-encrypted OOXML packages.
package agile

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"hash"
	"io"
	"os"
	"path/filepath"
	"unicode/utf16"

	cfb "github.com/abemedia/go-cfb"
)

var ErrPassword = errors.New("需要正确的打开密码")

var signature = []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}

const (
	encryptionNS = "http://schemas.microsoft.com/office/2006/encryption"
	passwordNS   = "http://schemas.microsoft.com/office/2006/keyEncryptor/password"
	chunkSize    = 4096
	spinCount    = 100000
)

var (
	verifierInput = []byte{0xfe, 0xa7, 0xd2, 0x76, 0x3b, 0x4b, 0x9e, 0x79}
	verifierHash  = []byte{0xd7, 0xaa, 0x0f, 0x6d, 0x30, 0x61, 0x34, 0x4e}
	keyBlock      = []byte{0x14, 0x6e, 0x0b, 0xe7, 0xab, 0xac, 0xd0, 0xd6}
	hmacKeyBlock  = []byte{0x5f, 0xb2, 0xad, 0x01, 0x0c, 0xb9, 0xe1, 0xf6}
	hmacValue     = []byte{0xa0, 0x67, 0x7f, 0x02, 0xb2, 0x2c, 0x84, 0x33}
)

type parameters struct {
	SaltSize        int    `xml:"saltSize,attr"`
	BlockSize       int    `xml:"blockSize,attr"`
	KeyBits         int    `xml:"keyBits,attr"`
	HashSize        int    `xml:"hashSize,attr"`
	CipherAlgorithm string `xml:"cipherAlgorithm,attr"`
	CipherChaining  string `xml:"cipherChaining,attr"`
	HashAlgorithm   string `xml:"hashAlgorithm,attr"`
	SaltValue       []byte `xml:"-"`
	Salt            string `xml:"saltValue,attr"`
}

type passwordKey struct {
	XMLName xml.Name `xml:"http://schemas.microsoft.com/office/2006/keyEncryptor/password encryptedKey"`
	parameters
	Spin         int    `xml:"spinCount,attr"`
	Verifier     string `xml:"encryptedVerifierHashInput,attr"`
	VerifierHash string `xml:"encryptedVerifierHashValue,attr"`
	Key          string `xml:"encryptedKeyValue,attr"`
}

type encryptor struct {
	URI string       `xml:"uri,attr"`
	Key *passwordKey `xml:"encryptedKey"`
}

type integrity struct {
	Key   string `xml:"encryptedHmacKey,attr"`
	Value string `xml:"encryptedHmacValue,attr"`
}

type descriptor struct {
	XMLName    xml.Name    `xml:"http://schemas.microsoft.com/office/2006/encryption encryption"`
	Data       parameters  `xml:"keyData"`
	Integrity  integrity   `xml:"dataIntegrity"`
	Encryptors []encryptor `xml:"keyEncryptors>keyEncryptor"`
}

func IsEncrypted(data []byte) bool { return bytes.HasPrefix(data, signature) }

func Reader(ctx context.Context, source *os.File, size int64, password string) (io.ReaderAt, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var header [8]byte
	if _, err := source.ReadAt(header[:], 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, err
	}
	if !IsEncrypted(header[:]) {
		return source, size, nil
	}
	if password == "" {
		return nil, 0, ErrPassword
	}
	data, err := io.ReadAll(source)
	if err != nil {
		return nil, 0, err
	}
	plain, err := Decrypt(data, password)
	return bytes.NewReader(plain), int64(len(plain)), err
}

// ProtectFile atomically writes an AES-256/SHA-512 Agile container.
func ProtectFile(ctx context.Context, source, dest, password string) error {
	return Save(ctx, dest, password, func(w io.Writer) error {
		f, err := os.Open(source)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, f)
		return err
	})
}

// Save serializes an OOXML package in memory and atomically publishes ciphertext.
func Save(ctx context.Context, dest, password string, write func(io.Writer) error) error {
	if password == "" {
		return ErrPassword
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer); err != nil {
		return err
	}
	raw := buffer.Bytes()
	defer clear(raw)
	newParams := func() parameters {
		salt := randomBytes(16)
		return parameters{16, 16, 256, 64, "AES", "ChainingModeCBC", "SHA512", salt, b64(salt)}
	}
	keyData, passwordData := newParams(), newParams()
	secret, verifier, macKey := randomBytes(32), randomBytes(16), randomBytes(64)
	defer clear(secret)
	base := passwordHash(passwordData, spinCount, password)
	defer clear(base)
	encPassword := func(data, block []byte) string {
		return b64(encryptCBC(data, derive(passwordData, base, block), passwordData.SaltValue))
	}
	pk := passwordKey{parameters: passwordData, Spin: spinCount,
		Verifier: encPassword(verifier, verifierInput), VerifierHash: encPassword(digest(sha512.New, verifier), verifierHash),
		Key: encPassword(secret, keyBlock)}
	pack := make([]byte, 8, 8+len(raw)+aes.BlockSize)
	binary.LittleEndian.PutUint64(pack, uint64(len(raw)))
	for i, part := range split(raw) {
		pack = append(pack, encryptCBC(part, secret, segmentIV(keyData, i))...)
	}
	mac := hmac.New(sha512.New, macKey)
	_, _ = mac.Write(pack)
	spec := descriptor{Data: keyData, Encryptors: []encryptor{{URI: passwordNS, Key: &pk}},
		Integrity: integrity{
			Key:   b64(encryptCBC(macKey, secret, iv(keyData, hmacKeyBlock))),
			Value: b64(encryptCBC(mac.Sum(nil), secret, iv(keyData, hmacValue))),
		}}
	info, err := xml.Marshal(spec)
	if err != nil {
		return err
	}
	header := []byte{4, 0, 4, 0, 0x40, 0, 0, 0}
	return writeContainer(ctx, dest, append(header, info...), pack)
}

func writeContainer(ctx context.Context, path string, info, pack []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".gooffice-agile-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if stat, err := os.Stat(path); err == nil {
		if err := f.Chmod(stat.Mode().Perm()); err != nil {
			return err
		}
	}
	w := cfb.NewWriterV3(f)
	for _, entry := range []struct {
		name string
		data []byte
	}{{"EncryptionInfo", info}, {"EncryptedPackage", pack}} {
		stream, err := w.CreateStream(entry.name)
		if err != nil {
			return err
		}
		_, err = stream.Write(entry.data)
		if err := errors.Join(err, stream.Close()); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func Decrypt(container []byte, password string) ([]byte, error) {
	if password == "" {
		return nil, ErrPassword
	}
	storage, err := cfb.NewReader(bytes.NewReader(container))
	if err != nil {
		return nil, err
	}
	info, err := readStream(storage, "EncryptionInfo", 1<<20)
	if err != nil {
		return nil, err
	}
	if len(info) < 8 || !bytes.Equal(info[:4], []byte{4, 0, 4, 0}) {
		return nil, errors.New("不支持此 Office 加密格式")
	}
	var spec descriptor
	if err := xml.Unmarshal(info[8:], &spec); err != nil {
		return nil, err
	}
	if err := spec.Data.validate(); err != nil {
		return nil, err
	}
	var key *passwordKey
	for _, entry := range spec.Encryptors {
		if entry.URI == passwordNS {
			key = entry.Key
			break
		}
	}
	if key == nil || key.Spin < 0 || key.Spin > 10_000_000 {
		return nil, errors.New("不支持此 Office 密钥加密方式")
	}
	if err := key.validate(); err != nil {
		return nil, err
	}
	base := passwordHash(key.parameters, key.Spin, password)
	defer clear(base)
	decPassword := func(data string, block []byte) ([]byte, error) {
		return decField(data, derive(key.parameters, base, block), key.SaltValue)
	}
	verifier, err := decPassword(key.Verifier, verifierInput)
	if err != nil || len(verifier) < key.SaltSize {
		return nil, errors.New("无效的 Office 密码验证信息")
	}
	want, err := decPassword(key.VerifierHash, verifierHash)
	if err != nil || len(want) < key.HashSize {
		return nil, errors.New("无效的 Office 密码校验值")
	}
	if !hmac.Equal(digest(key.hasher(), verifier[:key.SaltSize]), want[:key.HashSize]) {
		return nil, ErrPassword
	}
	secret, err := decPassword(key.Key, keyBlock)
	if err != nil || len(secret) < spec.Data.KeyBits/8 {
		return nil, errors.New("无效的 Office 文档密钥")
	}
	secret = secret[:spec.Data.KeyBits/8]
	defer clear(secret)
	pack, err := readStream(storage, "EncryptedPackage", int64(len(container)))
	if err != nil {
		return nil, err
	}
	return decryptPackage(spec, secret, pack)
}

func decryptPackage(spec descriptor, secret, pack []byte) ([]byte, error) {
	corrupt := errors.New("Office 加密文件不完整或已损坏")
	if len(pack) < 8 || (len(pack)-8)%aes.BlockSize != 0 {
		return nil, corrupt
	}
	key, err := decField(spec.Integrity.Key, secret, iv(spec.Data, hmacKeyBlock))
	if err != nil || len(key) < spec.Data.HashSize {
		return nil, corrupt
	}
	want, err := decField(spec.Integrity.Value, secret, iv(spec.Data, hmacValue))
	if err != nil || len(want) < spec.Data.HashSize {
		return nil, corrupt
	}
	mac := hmac.New(spec.Data.hasher(), key[:spec.Data.HashSize])
	_, _ = mac.Write(pack)
	if !hmac.Equal(mac.Sum(nil), want[:spec.Data.HashSize]) {
		return nil, corrupt
	}
	size := binary.LittleEndian.Uint64(pack[:8])
	if size > uint64(len(pack)-8) || (size+15)/16*16 != uint64(len(pack)-8) {
		return nil, corrupt
	}
	out := make([]byte, 0, len(pack)-8)
	block, _ := aes.NewCipher(secret)
	for i, part := range split(pack[8:]) {
		start := len(out)
		out = append(out, part...)
		cipher.NewCBCDecrypter(block, segmentIV(spec.Data, i)).CryptBlocks(out[start:], out[start:])
	}
	return out[:int(size)], nil
}

func readStream(r *cfb.Reader, name string, maxSize int64) ([]byte, error) {
	stream, err := r.OpenStream(name)
	if err != nil {
		return nil, err
	}
	if int64(stream.Size) < 0 || int64(stream.Size) > maxSize {
		return nil, errors.New("Office 加密数据大小无效")
	}
	return io.ReadAll(stream.Open())
}

func (p *parameters) validate() error {
	var err error
	p.SaltValue, err = base64.StdEncoding.DecodeString(p.Salt)
	h := p.hasher()
	if err != nil || len(p.SaltValue) != 16 || p.SaltSize != 16 || p.BlockSize != aes.BlockSize ||
		(p.KeyBits != 128 && p.KeyBits != 192 && p.KeyBits != 256) ||
		p.CipherAlgorithm != "AES" || p.CipherChaining != "ChainingModeCBC" || h == nil || p.HashSize != h().Size() {
		return errors.New("不支持此 Office 加密参数")
	}
	return nil
}

func (p parameters) hasher() func() hash.Hash {
	switch p.HashAlgorithm {
	case "SHA1":
		return sha1.New
	case "SHA256":
		return sha256.New
	case "SHA384":
		return sha512.New384
	case "SHA512":
		return sha512.New
	}
	return nil
}

func passwordHash(p parameters, iterations int, password string) []byte {
	passwordLE := make([]byte, 0, len(password)*2)
	for _, unit := range utf16.Encode([]rune(password)) {
		passwordLE = binary.LittleEndian.AppendUint16(passwordLE, unit)
	}
	defer clear(passwordLE)
	h := p.hasher()()
	h.Write(p.SaltValue)
	h.Write(passwordLE)
	sum := h.Sum(nil)
	var counter [4]byte
	for i := range iterations {
		binary.LittleEndian.PutUint32(counter[:], uint32(i))
		h.Reset()
		h.Write(counter[:])
		h.Write(sum)
		sum = h.Sum(sum[:0])
	}
	return sum
}

func derive(p parameters, base, tag []byte) []byte {
	return fitHash(digest(p.hasher(), base, tag), p.KeyBits/8)
}

func iv(p parameters, tag []byte) []byte {
	return fitHash(digest(p.hasher(), p.SaltValue, tag), aes.BlockSize)
}

func segmentIV(p parameters, index int) []byte {
	return iv(p, binary.LittleEndian.AppendUint32(nil, uint32(index)))
}

func fitHash(data []byte, n int) []byte {
	for len(data) < n {
		data = append(data, 0x36)
	}
	return data[:n]
}

func encryptCBC(data, key, iv []byte) []byte {
	out := make([]byte, (len(data)+15)/16*16)
	copy(out, data)
	block, _ := aes.NewCipher(key)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, out)
	return out
}

func decField(raw string, key, iv []byte) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errors.New("无效的 Office 加密字段")
	}
	block, _ := aes.NewCipher(key)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(data, data)
	return data, nil
}

func digest(h func() hash.Hash, parts ...[]byte) []byte {
	d := h()
	for _, data := range parts {
		d.Write(data)
	}
	return d.Sum(nil)
}

func b64(data []byte) string { return base64.StdEncoding.EncodeToString(data) }

func randomBytes(n int) []byte {
	out := make([]byte, n)
	_, _ = rand.Read(out)
	return out
}

func split(data []byte) func(func(int, []byte) bool) {
	return func(yield func(int, []byte) bool) {
		for i, start := 0, 0; start < len(data); i, start = i+1, start+chunkSize {
			if !yield(i, data[start:min(start+chunkSize, len(data))]) {
				return
			}
		}
	}
}
