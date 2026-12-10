package ofd

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/emmansun/gmsm/sm2"
	"github.com/emmansun/gmsm/sm3"
	"github.com/emmansun/gmsm/smx509"

	"onepage-office/internal/core/ooxml/xmlx"
)

type SignatureStatus uint8

const (
	SignatureUnsupported SignatureStatus = iota
	SignatureValid
	SignatureInvalid
)

type Signature struct {
	ID, Signer, Detail string
	Status             SignatureStatus
}

func (d *Document) Signatures() []Signature { return append([]Signature(nil), d.signatures...) }

var errUnsupportedSignature = errors.New("暂不支持此签章格式或摘要算法")
var sm2WithSM3 = asn1.ObjectIdentifier{1, 2, 156, 10197, 1, 501}

func (p *parser) readSignatures(index string, ids map[string]int) {
	root, err := p.xml(index)
	if err != nil {
		p.doc.signatures = append(p.doc.signatures, Signature{Status: SignatureInvalid, Detail: err.Error()})
		return
	}
	for _, entry := range root.Elements(Namespace, "Signature") {
		if p.ctx.Err() != nil {
			return
		}
		p.left--
		if p.left <= 0 {
			return
		}
		name := location(index, entry.Get("", "BaseLoc"))
		info := Signature{ID: entry.Get("", "ID")}
		err := p.readSignature(name, ids, &info)
		switch {
		case err == nil:
			info.Status = SignatureValid
		case errors.Is(err, errUnsupportedSignature):
			info.Status, info.Detail = SignatureUnsupported, err.Error()
		default:
			info.Status, info.Detail = SignatureInvalid, err.Error()
		}
		p.doc.signatures = append(p.doc.signatures, info)
	}
}

func (p *parser) readSignature(name string, ids map[string]int, report *Signature) error {
	raw, err := p.doc.archive.Read(name)
	if err != nil {
		return err
	}
	doc, err := xmlx.ParseContext(p.ctx, raw)
	if err != nil {
		return err
	}
	if !doc.Is(Namespace, "Signature") {
		return fmt.Errorf("签章描述 XML 无效")
	}
	signedInfo := doc.Child(Namespace, "SignedInfo")
	value, err := p.doc.archive.Read(location(name, elementText(doc, "SignedValue")))
	if err != nil {
		return err
	}
	signature, signatureErr := decodeSignature(value)
	imageData := sealPicture(signature.seal)
	if len(imageData) == 0 {
		sealLocation := elementText(signedInfo.Child(Namespace, "Seal"), "BaseLoc")
		if path := location(name, sealLocation); path != "" {
			if data, err := p.doc.archive.Read(path); err == nil {
				imageData = sealPicture(data)
				if len(imageData) == 0 {
					imageData = data
				}
			}
		}
	}
	if len(imageData) > 0 {
		for _, stamp := range signedInfo.Elements(Namespace, "StampAnnot") {
			id, ok := ids[stamp.Get("", "PageRef")]
			b := parseBox(stamp.Get("", "Boundary"))
			if !ok || !b.valid() {
				continue
			}
			p.doc.pages[id].seals = append(p.doc.pages[id].seals, object{
				imageData: imageData, transform: translation(b.x, b.y), bounds: box{w: b.w, h: b.h}, alpha: 255,
			})
		}
	}
	if signatureErr != nil {
		return signatureErr
	}
	if !signature.algorithm.Equal(sm2WithSM3) {
		return errUnsupportedSignature
	}
	cert, err := smx509.ParseCertificate(signature.certificate)
	if err != nil {
		return fmt.Errorf("无法解析签章证书：%w", err)
	}
	report.Signer = cert.Subject.CommonName
	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != sm2.P256() {
		return errUnsupportedSignature
	}
	sum := sm3.Sum(raw)
	if !bytes.Equal(signature.digest, sum[:]) || !sm2.VerifyASN1WithSM2(key, nil, signature.rawTBS, signature.signedValue) {
		return fmt.Errorf("电子签章签名值与文档摘要不匹配")
	}
	return p.verifyParts(name, signedInfo.Child(Namespace, "References"))
}

func (p *parser) verifyParts(name string, references *xmlx.Node) error {
	refs := references.Elements(Namespace, "Reference")
	if len(refs) == 0 {
		return fmt.Errorf("签章没有文件摘要")
	}
	method := strings.ToLower(references.Get("", "CheckMethod"))
	for _, r := range refs {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		p.left--
		if p.left <= 0 {
			return fmt.Errorf("签章引用数超过处理限制")
		}
		file := location(name, r.Get("", "FileRef"))
		raw, err := p.doc.archive.Read(file)
		if err != nil {
			return err
		}
		expected, err := base64.StdEncoding.DecodeString(elementText(r, "CheckValue"))
		if err != nil {
			return fmt.Errorf("文件 %s 的摘要无效", file)
		}
		var actual []byte
		switch method {
		case "sm3", "1.2.156.10197.1.401", "":
			v := sm3.Sum(raw)
			actual = v[:]
		case "sha256", "sha-256", "2.16.840.1.101.3.4.2.1":
			v := sha256.Sum256(raw)
			actual = v[:]
		case "sha1", "sha-1", "1.3.14.3.2.26":
			v := sha1.Sum(raw)
			actual = v[:]
		default:
			return errUnsupportedSignature
		}
		if !bytes.Equal(expected, actual) {
			return fmt.Errorf("签章所引用的文件 %s 摘要不匹配", file)
		}
	}
	return nil
}

type decodedSignature struct {
	rawTBS, seal, digest, certificate, signedValue []byte
	algorithm                                      asn1.ObjectIdentifier
}

func decodeSignature(value []byte) (decodedSignature, error) {
	var s decodedSignature
	fields := asnSequence(value)
	if len(fields) < 2 {
		return s, errUnsupportedSignature
	}
	tbs := asnSequence(fields[0].FullBytes)
	if len(tbs) < 5 || tbs[0].Tag != asn1.TagInteger || tbs[1].Tag != asn1.TagSequence {
		return s, errUnsupportedSignature
	}
	s.rawTBS = fields[0].FullBytes
	s.seal = tbs[1].FullBytes
	s.digest = asnBytes(tbs[3])
	switch {
	case len(fields) >= 4 && fields[1].Tag == asn1.TagOctetString:
		s.certificate = fields[1].Bytes
		_, _ = asn1.Unmarshal(fields[2].FullBytes, &s.algorithm)
		s.signedValue = asnBytes(fields[3])
	case len(tbs) >= 7:
		s.certificate = asnBytes(tbs[5])
		_, _ = asn1.Unmarshal(tbs[6].FullBytes, &s.algorithm)
		s.signedValue = asnBytes(fields[1])
	default:
		return s, errUnsupportedSignature
	}
	if len(s.digest) != sm3.Size || len(s.certificate) == 0 || len(s.signedValue) == 0 {
		return s, fmt.Errorf("电子签章数据不完整")
	}
	return s, nil
}

func asnSequence(data []byte) []asn1.RawValue {
	var raw asn1.RawValue
	remaining, err := asn1.Unmarshal(data, &raw)
	if err != nil || len(remaining) > 0 || raw.Class != asn1.ClassUniversal || raw.Tag != asn1.TagSequence || !raw.IsCompound {
		return nil
	}
	var fields []asn1.RawValue
	remaining = raw.Bytes
	for len(remaining) > 0 && len(fields) < 24 {
		var field asn1.RawValue
		remaining, err = asn1.Unmarshal(remaining, &field)
		if err != nil {
			return nil
		}
		fields = append(fields, field)
	}
	return fields
}

func asnBytes(raw asn1.RawValue) []byte {
	switch raw.Tag {
	case asn1.TagOctetString:
		return raw.Bytes
	case asn1.TagBitString:
		var v asn1.BitString
		if _, err := asn1.Unmarshal(raw.FullBytes, &v); err == nil && v.BitLength%8 == 0 {
			return v.Bytes
		}
	}
	return nil
}

func sealPicture(data []byte) []byte {
	seal := asnSequence(data)
	if len(seal) == 0 {
		return nil
	}
	info := asnSequence(seal[0].FullBytes)
	if len(info) < 4 {
		return nil
	}
	picture := asnSequence(info[3].FullBytes)
	if len(picture) < 2 || picture[1].Tag != asn1.TagOctetString {
		return nil
	}
	return picture[1].Bytes
}
