package sheet

import (
	"encoding/xml"
	"slices"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
)

type SparklineKind string

const (
	SparklineLine    SparklineKind = "line"
	SparklineColumn  SparklineKind = "column"
	SparklineWinLoss SparklineKind = "win_loss"
)

const spreadsheetX14 = "http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"

type Sparkline struct {
	At     Ref
	Source Range
	Kind   SparklineKind
	Color  string
}

type InsertSparkline struct {
	Sheet string
	Sparkline
}

func (s *Sheet) Sparklines() []Sparkline { return slices.Clone(s.sparklines) }

func (op InsertSparkline) Apply(w *Workbook) (Op, error) {
	target, err := w.requireSheet(op.Sheet)
	if err != nil {
		return nil, err
	}
	if target.Protected() {
		return nil, i18n.Error("sheet.m6.protected")
	}
	source := target
	if op.Source.Start.Sheet != "" {
		source, err = w.requireSheet(op.Source.Start.Sheet)
		if err != nil {
			return nil, err
		}
	}
	region, err := localRange(op.Source, source)
	if err != nil || !op.At.Valid() || op.At.Sheet != "" && w.Sheet(op.At.Sheet) != target ||
		region.Start.Row != region.End.Row && region.Start.Col != region.End.Col {
		return nil, i18n.Error("sheet.m6.invalidSparklineRange")
	}
	if op.Kind != SparklineLine && op.Kind != SparklineColumn && op.Kind != SparklineWinLoss {
		return nil, i18n.Error("sheet.m6.invalidSparklineRange")
	}
	for _, existing := range target.sparklines {
		if existing.At.Row == op.At.Row && existing.At.Col == op.At.Col {
			return nil, i18n.Error("sheet.m6.sparklineExists")
		}
	}
	at := Ref{Row: op.At.Row, Col: op.At.Col}
	region.Start.Sheet = source.name
	return w.reshape(Change{Sheet: target.name, Rng: Range{Start: at, End: at}, Structural: true}, [2]string{}, func() error {
		return w.file.AddSparkline(target.name, &excelize.SparklineOptions{
			Location: []string{FormatRef(at)}, Range: []string{advancedRangeText(region)}, Type: string(op.Kind), SeriesColor: op.Color,
		})
	})
}

type sparklineGroupXML struct {
	Type  string `xml:"type,attr"`
	Color struct {
		RGB string `xml:"rgb,attr"`
	} `xml:"colorSeries"`
	Items []struct {
		Source string `xml:"f"`
		At     string `xml:"sqref"`
	} `xml:"sparklines>sparkline"`
}

func (s *Sheet) readSparklines(d *xml.Decoder, start xml.StartElement) error {
	var group sparklineGroupXML
	if err := d.DecodeElement(&group, &start); err != nil {
		return err
	}
	kind := SparklineKind(group.Type)
	switch kind {
	case "":
		kind = SparklineLine
	case "stacked":
		kind = SparklineWinLoss
	case SparklineLine, SparklineColumn:
	default:
		return nil
	}
	for _, entry := range group.Items {
		at, atErr := ParseRef(entry.At)
		source, sourceErr := ParseRange(entry.Source)
		if atErr == nil && sourceErr == nil {
			s.sparklines = append(s.sparklines, Sparkline{At: at, Source: source, Kind: kind, Color: group.Color.RGB})
		}
	}
	return nil
}
