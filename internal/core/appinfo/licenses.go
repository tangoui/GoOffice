package appinfo

import (
	_ "embed"
	"encoding/csv"
	"strings"
)

//go:embed third-party-licenses.csv
var licensesCSV string

type ThirdPartyLicense struct {
	Component string
	URL       string
	Name      string
	Source    string
}

func ThirdPartyLicenses() ([]ThirdPartyLicense, error) {
	reader := csv.NewReader(strings.NewReader(licensesCSV))
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	entries := make([]ThirdPartyLicense, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, ThirdPartyLicense{Component: row[0], URL: row[1], Name: row[2]})
	}
	const source = "对应源码及构建脚本随同版本发布，文件名为 onepage-office-media-source.tar.gz。"
	// Assets bundled outside Go modules; Go modules come from the generated CSV.
	return append([]ThirdPartyLicense{
		{Component: "OpenCC dictionaries", Name: "Apache-2.0", URL: "https://github.com/BYVoid/OpenCC/blob/ver.1.1.9/LICENSE", Source: "1.1.9"},
		{Component: "Phrase Pinyin Data", Name: "MIT", URL: "https://github.com/mozillazg/phrase-pinyin-data/blob/v0.20.1/LICENSE", Source: "0.20.1"},
		{Component: "FFmpeg", Name: "LGPL-2.1-or-later", URL: "https://ffmpeg.org/legal.html", Source: "6.1.7 · " + source},
		{Component: "libmpv", Name: "LGPL-2.1-or-later", URL: "https://github.com/mpv-player/mpv/blob/v0.36.0/Copyright", Source: "0.36.0 · " + source},
		{Component: "PDFium", Name: "BSD-3-Clause AND Apache-2.0", URL: "https://pdfium.googlesource.com/pdfium/+/refs/heads/main/LICENSE",
			Source: "go-pdfium 内置的 WebAssembly 版本，含 FreeType、libjpeg-turbo、zlib、Little CMS、OpenJPEG、libpng 等依赖，各自许可证见 PDFium third_party 目录"},
		{Component: "Leptonica", Name: "BSD-2-Clause", URL: "https://github.com/DanBloomberg/leptonica/blob/master/leptonica-license.txt", Source: "随 Tesseract OCR 编译为 WebAssembly 内置"},
		{Component: "Tesseract OCR", Name: "Apache-2.0", URL: "https://github.com/tesseract-ocr/tesseract/blob/5.5.2/LICENSE", Source: "5.5.2 · 编译为 WebAssembly 内置"},
		{Component: "Noto Sans SC", Name: "OFL-1.1", URL: "https://github.com/notofonts/noto-cjk/blob/main/Sans/LICENSE", Source: "PDF 编辑回退字体子集"},
	}, entries...), nil
}
