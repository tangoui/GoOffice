package engine

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"io"
	"sync"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"golang.org/x/image/font/sfnt"
)

// Source: Google Fonts Noto Sans SC, instantiated at weight 400 and subset
// to Latin, punctuation and CJK. OFL 1.1: ../testdata/gen/OFL-NotoSansSC.txt.
//
//go:embed fonts/NotoSansSC-Regular.ttf.gz
var notoSansSC []byte

type embeddedFont struct {
	data []byte
	font *sfnt.Font
}

var pdfFont = sync.OnceValues(func() (embeddedFont, error) {
	r, err := gzip.NewReader(bytes.NewReader(notoSansSC))
	if err != nil {
		return embeddedFont{}, err
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		return embeddedFont{}, err
	}
	f, err := sfnt.Parse(raw)
	return embeddedFont{raw, f}, err
})

func (d *pdfDoc) loadFallbackFont(text string) (references.FPDF_FONT, error) {
	f, err := pdfFont()
	if err != nil {
		return "", err
	}
	var buffer sfnt.Buffer
	for _, r := range text {
		index, err := f.font.GlyphIndex(&buffer, r)
		if err != nil {
			return "", err
		}
		if index == 0 {
			return "", errors.New("PDF 回退字体中缺少字形：" + string(r))
		}
	}
	font, err := d.worker.FPDFText_LoadFont(&requests.FPDFText_LoadFont{
		Document: d.ref, Data: f.data, FontType: enums.FPDF_FONT_TRUETYPE, CID: true,
	})
	if err != nil {
		return "", err
	}
	return font.Font, nil
}
