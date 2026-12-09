package chart

import (
	"image/color"
	"testing"

	"gooffice/internal/core/chart"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

func TestColumnChartDrawsSignedValues(t *testing.T) {
	var list paint.List
	var labels []string
	Draw(&list, geom.R(40, 20, 200, 100), chart.Model{Kind: chart.Column, Series: []chart.Series{
		{Categories: []string{"北区", "南区"}, Values: []float64{4, -2}},
	}}, Options{Scale: 1, Label: func(label string, at geom.Point, size float32, ink color.NRGBA) {
		labels = append(labels, label)
	}})
	if len(labels) != 4 || labels[0] != "4" || labels[1] != "北区" || labels[2] != "-2" || labels[3] != "南区" {
		t.Fatalf("unexpected labels %q", labels)
	}
}
