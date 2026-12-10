// Package chart holds the data shared by spreadsheet and presentation charts.
package chart

import (
	"errors"
	"math"
	"strconv"

	"onepage-office/internal/core/ooxml/xmlx"
)

type Kind string

const (
	Column   Kind = "column"
	Bar      Kind = "bar"
	Line     Kind = "line"
	Pie      Kind = "pie"
	Doughnut Kind = "doughnut"
)

const Namespace = "http://schemas.openxmlformats.org/drawingml/2006/chart"

type Model struct {
	Kind   Kind
	Series []Series
}

type Series struct {
	Name       string
	Categories []string
	Values     []float64
}

var ErrUnsupported = errors.New("不支持的图表类型")

func Read(data []byte) (Model, error) {
	return ReadWithSource(data, nil)
}

// ReadWithSource uses live values for formulas resolved by source. Unresolved
// formulas retain the values supplied by the chart cache.
func ReadWithSource(data []byte, source func(string) ([]string, bool)) (Model, error) {
	node, err := xmlx.Parse(data)
	if err != nil {
		return Model{}, err
	}
	ns := node.Namespace()
	plot := node.Child(ns, "chart").Child(ns, "plotArea")
	for _, kind := range []Kind{Column, Line, Pie, Doughnut} {
		part := plot.Child(ns, kind.element())
		if part == nil {
			continue
		}
		if kind == Column && part.Child(ns, "barDir").Get("", "val") == "bar" {
			kind = Bar
		}
		model := Model{Kind: kind}
		for _, ser := range part.Elements(ns, "ser") {
			name := ser.Child(ns, "tx").Child(ns, "v").Content()
			if name == "" {
				names := readPoints(ser.Child(ns, "tx"), ns, source)
				if len(names) != 0 {
					name = names[0]
				}
			}
			item := Series{Name: name, Categories: readPoints(ser.Child(ns, "cat"), ns, source)}
			for _, value := range readPoints(ser.Child(ns, "val"), ns, source) {
				n, err := strconv.ParseFloat(value, 64)
				if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
					n = 0
				}
				item.Values = append(item.Values, n)
			}
			if len(item.Values) > 0 {
				model.Series = append(model.Series, item)
			}
		}
		return model, nil
	}
	return Model{}, ErrUnsupported
}

func readPoints(parent *xmlx.Node, ns string, source func(string) ([]string, bool)) []string {
	for _, names := range [][3]string{{"strLit", "strRef", "strCache"}, {"numLit", "numRef", "numCache"}} {
		cache := parent.Child(ns, names[0])
		if cache == nil {
			ref := parent.Child(ns, names[1])
			if formula := ref.Child(ns, "f").Content(); formula != "" && source != nil {
				if resolved, ok := source(formula); ok {
					return resolved
				}
			}
			cache = ref.Child(ns, names[2])
		}
		if cache == nil {
			continue
		}
		var values []string
		for _, point := range cache.Elements(ns, "pt") {
			// Worksheet ranges contain at most 1,048,576 rows.
			i, err := strconv.Atoi(point.Get("", "idx"))
			if err != nil || i < 0 || i >= 1<<20 {
				continue
			}
			if i >= len(values) {
				values = append(values, make([]string, i-len(values)+1)...)
			}
			values[i] = point.Child(ns, "v").Content()
		}
		count := cache.Child(ns, "ptCount").Int("", "val")
		if count > len(values) && count <= 1<<20 {
			values = append(values, make([]string, count-len(values))...)
		}
		return values
	}
	return nil
}

func (k Kind) element() string {
	switch k {
	case Column, Bar:
		return "barChart"
	case Line:
		return "lineChart"
	case Pie:
		return "pieChart"
	case Doughnut:
		return "doughnutChart"
	}
	return ""
}
