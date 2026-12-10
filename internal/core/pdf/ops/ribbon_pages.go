package ops

import (
	"context"
	"io"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"onepage-office/internal/core/pdf/atomicfile"
)

func ImportPageImage(ctx context.Context, source, target string) error {
	img, err := os.Open(source)
	if err != nil {
		return err
	}
	defer img.Close()
	return atomicfile.Write(ctx, target, func(w io.Writer) error {
		return api.ImportImages(ctx, nil, w, []io.Reader{img}, nil, pageConfig())
	})
}

func LayoutPages(ctx context.Context, source, target string, count int) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	conf := pageConfigWithPassword(ctx)
	layout, err := api.PDFNUpConfig(count, "form:A4, border:off", conf)
	if err != nil {
		return err
	}
	return atomicfile.Write(ctx, target, func(out io.Writer) error {
		return api.NUp(ctx, in, out, nil, nil, layout, conf)
	})
}
