// Package sheet provides a headless spreadsheet model.
package sheet

import "onepage-office/internal/core/sheet/internal/address"

const (
	MaxRows = address.MaxRows
	MaxCols = address.MaxCols
)

type Ref = address.Ref
type Range = address.Range

// ParseRef reads an A1 cell address.
func ParseRef(s string) (Ref, error) { return address.ParseRef(s) }

// FormatRef writes an A1 cell address.
func FormatRef(r Ref) string { return address.FormatRef(r) }

// ParseRange reads a single cell or an A1 rectangle.
func ParseRange(s string) (Range, error) { return address.ParseRange(s) }
