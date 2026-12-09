package engine

import (
	"bytes"
	"context"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"software.sslmate.com/src/go-pkcs12"
)

type SigningIdentity struct {
	Certificate *x509.Certificate
	Chain       []*x509.Certificate
	Key         crypto.Signer
}

func DecodeSigningIdentity(data []byte, password string) (SigningIdentity, error) {
	privateKey, cert, chain, err := pkcs12.DecodeChain(data, password)
	if err != nil {
		return SigningIdentity{}, err
	}
	signer, ok := privateKey.(crypto.Signer)
	if !ok || cert == nil {
		return SigningIdentity{}, errors.New("pdf: missing signing certificate or private key")
	}
	return SigningIdentity{Certificate: cert, Chain: chain, Key: signer}, nil
}

type SignatureOptions struct {
	Page    int
	Visible bool
}

const pdfSignatureSpace = 32768

// SignPDF appends a PAdES B-B approval signature, preserving earlier revisions.
func SignPDF(ctx context.Context, doc Doc, identity SigningIdentity, opt SignatureOptions) ([]byte, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: certificate signing requires a PDF document")
	}
	if identity.Certificate == nil || identity.Key == nil {
		return nil, errors.New("pdf: missing signing certificate or private key")
	}
	cert := identity.Certificate
	now := time.Now().UTC()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) ||
		cert.KeyUsage != 0 && cert.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0 {
		return nil, errors.New("pdf: certificate is expired, not yet valid or unsuitable for signing")
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = src.password, src.password
	m, err := api.ReadAndValidate(ctx, bytes.NewReader(src.source), conf)
	if err != nil {
		return nil, err
	}
	if m.Encrypt != nil {
		return nil, errors.New("pdf: remove document encryption before signing")
	}
	if m.HeaderVersion == nil || *m.HeaderVersion < model.V14 {
		return nil, errors.New("pdf: signing requires PDF version 1.4 or later")
	}
	// A certification signature may forbid changes to the file.
	catalog, err := m.Catalog()
	if err != nil {
		return nil, err
	}
	if perms, err := m.DereferenceDict(catalog["Perms"]); err != nil {
		return nil, err
	} else if perms["DocMDP"] != nil {
		return nil, errors.New("pdf: the document already has a certification signature")
	}
	rangeTemplate := types.Array{types.Integer(0), types.Integer(1999999999), types.Integer(1999999998), types.Integer(1999999997)}
	marker := strings.Repeat("0", 2*pdfSignatureSpace)
	mark := types.Dict{
		"Type": types.Name("Sig"), "Filter": types.Name("Adobe.PPKLite"),
		"SubFilter": types.Name("ETSI.CAdES.detached"), "M": types.StringLiteral(types.DateString(now)),
		"ByteRange": rangeTemplate, "Contents": types.HexLiteral(marker),
	}
	sigRef, err := appendSignatureObject(m, mark)
	if err != nil {
		return nil, err
	}
	if err := appendSignatureField(ctx, src, m, catalog, *sigRef, opt); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Grow(len(src.source) + len(marker) + 2048)
	out.Write(src.source)
	out.WriteByte('\n')
	m.Write.Increment = true
	m.Write.Offset = int64(out.Len())
	if err := api.WriteIncrement(ctx, m, &out); err != nil {
		return nil, err
	}
	data := out.Bytes()
	increment := data[len(src.source):]
	rangeBytes := []byte(rangeTemplate.PDFString())
	rangeStart := bytes.Index(increment, rangeBytes)
	start := bytes.Index(increment, []byte("<"+marker+">"))
	if rangeStart < 0 || start < 0 || bytes.Count(increment, rangeBytes) != 1 {
		return nil, errors.New("pdf: unable to locate signing placeholders")
	}
	start += len(src.source)
	end := start + len(marker) + 2
	ranges := fmt.Sprintf("[0 %10d %10d %10d]", start, end, len(data)-end)
	if len(ranges) != len(rangeBytes) {
		return nil, errors.New("pdf: file exceeds signing size limit")
	}
	copy(increment[rangeStart:], ranges)
	hash := sha256.New()
	hash.Write(data[:start])
	hash.Write(data[end:])
	signature, err := makePAdESCMS(identity, hash.Sum(nil))
	if err != nil {
		return nil, err
	}
	if len(signature) > pdfSignatureSpace {
		return nil, errors.New("pdf: certificate chain exceeds signing capacity")
	}
	hex.Encode(data[start+1:end-1], signature)
	return data, ctx.Err()
}

func appendSignatureObject(m *model.Context, object types.Object) (*types.IndirectRef, error) {
	ref, err := m.IndRefForNewObject(object)
	if err == nil {
		m.Write.IncrementWithObjNr(ref.ObjectNumber.Value())
	}
	return ref, err
}

func appendSignatureField(ctx context.Context, src *pdfDoc, m *model.Context, catalog types.Dict, sig types.IndirectRef, opt SignatureOptions) error {
	page, pageRef, _, err := m.PageDict(ctx, opt.Page+1, false)
	if err != nil {
		return err
	}
	if pageRef == nil {
		return ErrPage
	}
	form, err := m.DereferenceDict(catalog["AcroForm"])
	if err != nil {
		return err
	}
	if form == nil {
		form = types.NewDict()
	}
	fields, err := m.DereferenceArray(form["Fields"])
	if err != nil {
		return err
	}
	annots, err := m.DereferenceArray(page["Annots"])
	if err != nil {
		return err
	}
	field := types.Dict{
		"Type": types.Name("Annot"), "Subtype": types.Name("Widget"), "FT": types.Name("Sig"),
		"T": types.StringLiteral(fmt.Sprintf("GoOfficeSignature%d", sig.ObjectNumber.Value())),
		"P": *pageRef, "V": sig, "Rect": types.NewNumberArray(0, 0, 0, 0), "F": types.Integer(4),
	}
	if opt.Visible {
		g, err := src.geometry(opt.Page)
		if err != nil {
			return err
		}
		w, h := math.Min(156, g.width*.8), math.Min(36, g.height*.16)
		region := normalizedRect(g.toPDF(Point{g.width*.9 - w, g.height*.9 - h}), g.toPDF(Point{g.width * .9, g.height * .9}))
		field["Rect"] = types.NewNumberArray(region.Min.X, region.Min.Y, region.Max.X, region.Max.Y)
		appearance, err := makeSignatureAppearance(m)
		if err != nil {
			return err
		}
		field["AP"] = types.Dict{"N": *appearance}
	}
	ref, err := appendSignatureObject(m, field)
	if err != nil {
		return err
	}
	form["Fields"] = append(fields, *ref)
	form["SigFlags"] = types.Integer(3)
	if formRef, ok := catalog["AcroForm"].(types.IndirectRef); ok {
		m.Write.IncrementWithObjNr(formRef.ObjectNumber.Value())
	} else {
		catalog["AcroForm"] = form
		m.Write.IncrementWithObjNr(m.Root.ObjectNumber.Value())
	}
	page["Annots"] = append(annots, *ref)
	m.Write.IncrementWithObjNr(pageRef.ObjectNumber.Value())
	return nil
}

func makeSignatureAppearance(m *model.Context) (*types.IndirectRef, error) {
	// Draw a certificate seal with PDF vector operators so the appearance
	// remains independent of system fonts and the certificate's script.
	art := "q .94 .97 1 rg 0 0 156 36 re f .17 .41 .68 RG 1.4 w 1 1 154 34 re S 12 7 22 22 re S 17 18 m 21 13 l 29 23 l S 45 23 m 142 23 l 45 17 m 142 17 l 45 11 m 116 11 l S Q"
	appearance, err := m.NewStreamDictForBuf([]byte(art))
	if err != nil {
		return nil, err
	}
	appearance.Dict["Type"] = types.Name("XObject")
	appearance.Dict["Subtype"] = types.Name("Form")
	appearance.Dict["BBox"] = types.NewNumberArray(0, 0, 156, 36)
	appearance.Dict["Resources"] = types.NewDict()
	if err := appearance.Encode(); err != nil {
		return nil, err
	}
	return appendSignatureObject(m, *appearance)
}
