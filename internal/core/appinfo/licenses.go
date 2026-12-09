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
	const source = "对应源码及构建脚本随同版本发布，文件名为 gooffice-media-source.tar.gz。"
	return append([]ThirdPartyLicense{
		{Component: "OpenCC dictionaries", Name: "Apache-2.0", URL: "https://github.com/BYVoid/OpenCC/blob/ver.1.1.9/LICENSE", Source: "1.1.9"},
		{Component: "Phrase Pinyin Data", Name: "MIT", URL: "https://github.com/mozillazg/phrase-pinyin-data/blob/v0.20.1/LICENSE", Source: "0.20.1"},
		{Component: "go-pinyin", Name: "MIT", URL: "https://github.com/mozillazg/go-pinyin/blob/v0.21.0/LICENSE", Source: "0.21.0"},
		{Component: "FFmpeg", Name: "LGPL-2.1-or-later", URL: "https://ffmpeg.org/legal.html", Source: "6.1.7 · " + source},
		{Component: "libmpv", Name: "LGPL-2.1-or-later", URL: "https://github.com/mpv-player/mpv/blob/v0.36.0/Copyright", Source: "0.36.0 · " + source},
		{Component: "Tesseract OCR", Name: "Apache-2.0", URL: "https://github.com/tesseract-ocr/tesseract/blob/5.5.2/LICENSE", Source: "5.5.2 · 编译为 WebAssembly 内置"},
		{Component: "Noto Sans SC", Name: "OFL-1.1", URL: "https://github.com/notofonts/noto-cjk/blob/main/Sans/LICENSE", Source: "PDF 编辑回退字体子集"},
		{Component: "kbinani/screenshot", Name: "MIT", URL: "https://github.com/kbinani/screenshot/blob/089614a94018/LICENSE"},
		{Component: "gen2brain/shm", Name: "BSD-3-Clause", URL: "https://github.com/gen2brain/shm/blob/v0.1.0/LICENSE"},
		{Component: "godbus/dbus", Name: "BSD-2-Clause", URL: "https://github.com/godbus/dbus/blob/v5.1.0/LICENSE"},
		{Component: "jezek/xgb", Name: "BSD-3-Clause", URL: "https://github.com/jezek/xgb/blob/v1.1.1/LICENSE"},
		{Component: "lxn/win", Name: "BSD-3-Clause", URL: "https://github.com/lxn/win/blob/a377121e959e/LICENSE"},
		{Component: "go-pkcs12", Name: "BSD-3-Clause", URL: "https://github.com/SSLMate/go-pkcs12/blob/v0.7.3/LICENSE"},
	}, entries...), nil
}
