package sheet

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet/internal/address"
)

// PrintSettings holds the print metadata from a worksheet. Margins are in
// inches and breaks are zero-based indices of the first track on the next page.
type PrintSettings struct {
	TitleRows, TitleColumns PrintTracks
	Header, Footer          string
	Areas                   []Range
	RowBreaks               []int
	ColumnBreaks            []int
	Margins                 PrintMargins
	PaperSize               int
	Scale                   int
	FitWidth                int
	FitHeight               int
	Fit                     bool
	Landscape               bool
	OverThenDown            bool
	Grid, Headings          bool
	CenterX, CenterY        bool
	BlackAndWhite           bool
}

// PrintTracks is a one-based inclusive span. Its zero value repeats no tracks.
type PrintTracks struct{ First, Last int }

func (t PrintTracks) Contains(index int) bool {
	return t.First > 0 && index+1 >= t.First && index+1 <= t.Last
}

type PrintMargins struct {
	Left, Top, Right, Bottom float64
}

func (s *Sheet) PrintSettings() PrintSettings {
	p := s.print
	p.Areas = slices.Clone(p.Areas)
	p.RowBreaks = slices.Clone(p.RowBreaks)
	p.ColumnBreaks = slices.Clone(p.ColumnBreaks)
	return p
}

type sheetPrintXML struct {
	settings     PrintSettings
	headerFooter struct {
		Header string `xml:"oddHeader"`
		Footer string `xml:"oddFooter"`
	}
	options struct {
		Grid     bool `xml:"gridLines,attr"`
		Headings bool `xml:"headings,attr"`
		CenterX  bool `xml:"horizontalCentered,attr"`
		CenterY  bool `xml:"verticalCentered,attr"`
	}
	setup struct {
		Paper         int    `xml:"paperSize,attr"`
		Scale         int    `xml:"scale,attr"`
		FitWidth      *int   `xml:"fitToWidth,attr"`
		FitHeight     *int   `xml:"fitToHeight,attr"`
		Orientation   string `xml:"orientation,attr"`
		Order         string `xml:"pageOrder,attr"`
		BlackAndWhite bool   `xml:"blackAndWhite,attr"`
	}
	properties struct {
		Fit bool `xml:"fitToPage,attr"`
	}
	margins struct {
		Left   *float64 `xml:"left,attr"`
		Right  *float64 `xml:"right,attr"`
		Top    *float64 `xml:"top,attr"`
		Bottom *float64 `xml:"bottom,attr"`
	}
}

type pageBreakXML struct {
	Breaks []struct {
		Index  int  `xml:"id,attr"`
		Manual bool `xml:"man,attr"`
	} `xml:"brk"`
}

func (b pageBreakXML) manual() []int {
	var indices []int
	for _, b := range b.Breaks {
		if b.Manual && b.Index > 0 {
			indices = append(indices, b.Index)
		}
	}
	slices.Sort(indices)
	return slices.Compact(indices)
}

func (x *sheetPrintXML) finish() {
	p := &x.settings
	p.Header, p.Footer = x.headerFooter.Header, x.headerFooter.Footer
	p.PaperSize, p.Scale = x.setup.Paper, x.setup.Scale
	p.Fit, p.FitWidth, p.FitHeight = x.properties.Fit, 1, 1
	if x.setup.FitWidth != nil {
		p.FitWidth = max(0, *x.setup.FitWidth)
	}
	if x.setup.FitHeight != nil {
		p.FitHeight = max(0, *x.setup.FitHeight)
	}
	p.Landscape, p.OverThenDown = x.setup.Orientation == "landscape", x.setup.Order == "overThenDown"
	p.BlackAndWhite = x.setup.BlackAndWhite
	p.Grid, p.Headings, p.CenterX, p.CenterY = x.options.Grid, x.options.Headings, x.options.CenterX, x.options.CenterY
	p.Margins = PrintMargins{
		Left: printMargin(x.margins.Left, .7), Right: printMargin(x.margins.Right, .7),
		Top: printMargin(x.margins.Top, .75), Bottom: printMargin(x.margins.Bottom, .75),
	}
}

func (s *Sheet) addPrintTitles(formula string) {
	formula = strings.TrimSpace(strings.TrimPrefix(formula, "="))
	for formula != "" {
		name, n := address.ReadSheet(formula)
		formula = formula[n:]
		part, rest, _ := strings.Cut(formula, ",")
		formula = strings.TrimSpace(rest)
		if name != "" && !strings.EqualFold(name, s.name) {
			continue
		}
		if rows, err := ParsePrintTracks(part, true); err == nil {
			s.print.TitleRows = rows
		} else if columns, err := ParsePrintTracks(part, false); err == nil {
			s.print.TitleColumns = columns
		}
	}
}

func ParsePrintTracks(value string, rows bool) (PrintTracks, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "$", ""))
	if value == "" {
		return PrintTracks{}, nil
	}
	a, b, span := strings.Cut(value, ":")
	if !span {
		b = a
	}
	index := func(value string) int {
		if rows {
			n, _ := strconv.Atoi(value)
			if n <= MaxRows {
				return n
			}
		} else if ref, err := address.ParseRef(value + "1"); err == nil && ref.Row == 0 {
			return ref.Col + 1
		}
		return 0
	}
	first, last := index(a), index(b)
	if first <= 0 || last < first {
		return PrintTracks{}, i18n.Error("sheet.print.invalidRepeatRange")
	}
	return PrintTracks{first, last}, nil
}

func (t PrintTracks) Format(rows bool) string {
	if t.First == 0 {
		return ""
	}
	track := func(n int) string {
		if rows {
			return "$" + strconv.Itoa(n)
		}
		ref := address.FormatRef(Ref{Col: n - 1, AbsCol: true})
		return strings.TrimSuffix(ref, "1")
	}
	return track(t.First) + ":" + track(t.Last)
}

func printMargin(value *float64, fallback float64) float64 {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
		return fallback
	}
	return *value
}

func (s *Sheet) addPrintAreas(formula string) {
	formula = strings.TrimSpace(strings.TrimPrefix(formula, "="))
	for len(formula) != 0 {
		rng, n := address.ReadRange(formula)
		if n == 0 {
			return
		}
		formula = strings.TrimSpace(formula[n:])
		if formula != "" && formula[0] != ',' {
			return
		}
		if rng.Start.Sheet == "" || strings.EqualFold(rng.Start.Sheet, s.Name()) {
			s.print.Areas = append(s.print.Areas, rng)
		}
		formula = strings.TrimSpace(strings.TrimPrefix(formula, ","))
	}
}
