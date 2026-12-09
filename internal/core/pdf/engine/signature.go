package engine

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// VerifySignatures returns pdfcpu's evidence for every signature revision.
// If roots is nil, the host's trusted certificate roots are used.
func VerifySignatures(ctx context.Context, doc Doc, roots *x509.CertPool) ([]*model.SignatureValidationResult, error) {
	src, ok := doc.(*pdfDoc)
	if !ok {
		return nil, errors.New("pdf: signature verification requires a PDFium document")
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW, conf.OwnerPW = src.password, src.password
	conf.Cmd = model.VALIDATESIGNATURES
	reader := bytes.NewReader(src.source)
	m, err := api.ReadValidateAndOptimize(ctx, reader, conf, nil)
	if err != nil {
		return nil, err
	}
	if len(m.Signatures) == 0 && !m.SignatureExist && m.URSignature == nil {
		return nil, nil
	}
	if roots == nil {
		roots, err = x509.SystemCertPool()
		if err != nil {
			return nil, err
		}
	}
	results, err := pdfcpu.ValidateSignaturesWithCertificatePool(ctx, reader, m, true, roots)
	if err != nil {
		return nil, err
	}
	for _, result := range results {
		if result.DocModified == model.Unknown && signatureHasLaterRevision(m, result.ObjNr, src.source) {
			result.DocModified = model.True
		}
	}
	return results, nil
}

func signatureHasLaterRevision(m *model.Context, object int, data []byte) bool {
	if object <= 0 {
		return false
	}
	field, err := m.DereferenceDict(*types.NewIndirectRef(object, 0))
	if err != nil {
		return false
	}
	sig, err := m.DereferenceDict(field["V"])
	if err != nil {
		return false
	}
	ranges := sig.ArrayEntry("ByteRange")
	if len(ranges) != 4 {
		return false
	}
	offset, offsetOK := ranges[2].(types.Integer)
	length, lengthOK := ranges[3].(types.Integer)
	end := int(offset) + int(length)
	return offsetOK && lengthOK && offset >= 0 && length >= 0 && end > 0 && end < len(data) &&
		bytes.HasSuffix(bytes.TrimSpace(data[:end]), []byte("%%EOF")) &&
		bytes.HasSuffix(bytes.TrimSpace(data[end:]), []byte("%%EOF"))
}
