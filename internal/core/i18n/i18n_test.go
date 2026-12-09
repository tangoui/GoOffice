package i18n

import (
	"testing"
	"testing/fstest"
	"time"

	tango "github.com/tangoui/tango/i18n"
	"golang.org/x/text/currency"
)

func TestLocaleFallback(t *testing.T) {
	t.Cleanup(func() { SetLocale("") })
	if err := tango.Load(fstest.MapFS{"en.json": {Data: []byte(`{"test.locale.englishOnly":"English fallback"}`)}}, "."); err != nil {
		t.Fatal(err)
	}
	SetLocale("zh-Hant-HK")
	if got := Locale(); got != "zh-TW" {
		t.Errorf("matched locale = %q, want zh-TW", got)
	}
	if got := T("test.locale.englishOnly"); got != "English fallback" {
		t.Errorf("English fallback = %q", got)
	}
	if got := T("test.locale.unknown"); got != "test.locale.unknown" {
		t.Errorf("missing key = %q", got)
	}
	SetLocale("fr-CA")
	if got := Locale(); got != "en" {
		t.Errorf("unsupported locale = %q, want en", got)
	}
	SetLocale("")
	if got := Locale(); got != tango.Match(tango.Preferred(), Supported()) {
		t.Errorf("system locale = %q, preferred %v", got, tango.Preferred())
	}
}

func TestPluralRules(t *testing.T) {
	t.Cleanup(func() { SetLocale("") })
	SetLocale("en")
	if got := N("home.fileCount", 1); got != "1 file" {
		t.Errorf("singular = %q", got)
	}
	if got := N("home.fileCount", 2); got != "2 files" {
		t.Errorf("plural = %q", got)
	}
	if got := N("home.fileCount", 1234); got != "1,234 files" {
		t.Errorf("formatted plural count = %q", got)
	}
	SetLocale("ja")
	if got := N("home.fileCount", 1); got != "1 件のファイル" {
		t.Errorf("Japanese count = %q", got)
	}
}

func TestNumberFormatByLocale(t *testing.T) {
	t.Cleanup(func() { SetLocale("") })
	date := time.Date(2026, time.December, 9, 14, 5, 0, 0, time.UTC)
	SetLocale("en")
	if got := FormatNumber(12345.5); got != "12,345.5" {
		t.Errorf("English number = %q", got)
	}
	if got := FormatDate(date); got != "12/9/2026" {
		t.Errorf("English date = %q", got)
	}
	if got := FormatCurrency(1234.5, currency.USD); got != "$1,234.50" {
		t.Errorf("English currency = %q", got)
	}
	SetLocale("ja-JP")
	if got := FormatNumber(12345.5); got != "12,345.5" {
		t.Errorf("Japanese number = %q", got)
	}
	if got := FormatDate(date); got != "2026/12/09" {
		t.Errorf("Japanese date = %q", got)
	}
	if got := FormatCurrency(1234.5, currency.JPY); got != "￥1,234" {
		t.Errorf("Japanese currency = %q", got)
	}
}
