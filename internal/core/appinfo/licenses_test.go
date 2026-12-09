package appinfo

import (
	"testing"
)

func TestThirdPartyLicenses(t *testing.T) {
	licenses, err := ThirdPartyLicenses()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"FFmpeg":                          "LGPL-2.1-or-later",
		"libmpv":                          "LGPL-2.1-or-later",
		"Tesseract OCR":                   "Apache-2.0",
		"PDFium":                          "BSD-3-Clause AND Apache-2.0",
		"Leptonica":                       "BSD-2-Clause",
		"Noto Sans SC":                    "OFL-1.1",
		"github.com/tangoui/tango":        "MIT",
		"github.com/klippa-app/go-pdfium": "MIT",
		"github.com/xuri/excelize/v2":     "BSD-3-Clause",
	}
	for _, entry := range licenses {
		if entry.Component == "" || entry.Name == "" || entry.Name == "Unknown" || entry.URL == "" {
			t.Fatalf("invalid third-party component: %+v", entry)
		}
		if want[entry.Component] == entry.Name {
			delete(want, entry.Component)
		}
	}
	if len(want) > 0 {
		t.Fatalf("missing notices: %v", want)
	}
}
