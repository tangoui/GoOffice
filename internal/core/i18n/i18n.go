// Package i18n provides OnePage Office's embedded interface messages and display formats.
package i18n

import (
	"embed"
	"math"
	"sync"
	"time"

	tango "github.com/tangoui/tango/i18n"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

//go:embed locales/*.json
var catalogs embed.FS

func init() {
	if err := tango.Load(catalogs, "locales"); err != nil {
		panic(err)
	}
}

// Supported returns the languages available in the app's embedded catalog.
func Supported() []string { return tango.Supported() }

// SetLocale overrides the system language. An empty tag restores system matching.
func SetLocale(tag string) {
	if tag != "" {
		tag = tango.Match([]string{tag}, Supported())
	}
	tango.SetLocale(tag)
}

func Locale() string { return tango.Locale() }

// T interpolates name/value pairs into the message for key.
func T(key string, args ...any) string { return tango.T(key, args...) }

type messageError string

func (e *messageError) Error() string { return T(string(*e)) }

// Error creates a localized error. Each call returns a distinct value suitable for a sentinel.
func Error(key string) error {
	e := messageError(key)
	return &e
}

// ByLocale builds read-only UI lookup data lazily and shares it across frames.
func ByLocale[V any](build func() V) func() V {
	var values sync.Map
	return func() V {
		tag := Locale()
		if value, ok := values.Load(tag); ok {
			return value.(V)
		}
		value := build()
		if tag == Locale() {
			cached, _ := values.LoadOrStore(tag, value)
			return cached.(V)
		}
		return value
	}
}

// N localizes the count and selects the message's CLDR plural form.
func N(key string, count int, args ...any) string {
	return tango.N(key, count, append([]any{"number", FormatNumber(count)}, args...)...)
}

func printer() *message.Printer { return message.NewPrinter(language.Make(Locale())) }

// FormatNumber formats interface numbers. Document format codes are independent.
func FormatNumber(value any) string { return printer().Sprint(number.Decimal(value)) }

// FormatDate formats a date in the time zone carried by value.
func FormatDate(value time.Time) string { return value.Format(T("format.date")) }

// FormatCurrency uses the current locale and the given ISO 4217 currency.
func FormatCurrency(value float64, unit currency.Unit) string {
	p := printer()
	symbol := p.Sprint(currency.Symbol(unit))
	if symbol == unit.String() {
		symbol += "\u00a0"
	}
	scale, _ := currency.Standard.Rounding(unit)
	amount := p.Sprint(number.Decimal(math.Abs(value), number.Scale(scale)))
	if value < 0 {
		return "-" + symbol + amount
	}
	return symbol + amount
}
