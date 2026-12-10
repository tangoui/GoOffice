package sheet

import (
	"bytes"
	"context"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"onepage-office/internal/core/pdf/atomicfile"
)

func PicturesToPDF(ctx context.Context, path string, pictures [][]byte) error {
	images := make([]io.Reader, 0, len(pictures))
	for _, picture := range pictures {
		images = append(images, bytes.NewReader(picture))
	}
	return atomicfile.Write(ctx, path, func(out io.Writer) error {
		return api.ImportImages(ctx, nil, out, images, pdfcpu.DefaultImportConfig(), model.NewDefaultConfiguration())
	})
}
