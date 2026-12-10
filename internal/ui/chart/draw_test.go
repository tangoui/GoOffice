package chart

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"testing"

	"onepage-office/internal/core/chart"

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

func TestChartKindsMatchGolden(t *testing.T) {
	const width, height = 430, 192
	var list paint.List
	list.Fill(geom.R(0, 0, width, height), geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	kinds := []chart.Kind{chart.Column, chart.Bar, chart.Line, chart.Pie, chart.Doughnut}
	for i, kind := range kinds {
		r := geom.R(float32(i%3)*140+10, float32(i/3)*94+5, 128, 90)
		Draw(&list, r, chart.Model{Kind: kind,
			Series: []chart.Series{{Categories: []string{"Q1", "Q2", "Q3", "Q4"}, Values: []float64{12, 8, 17, 9}}},
		}, Options{Scale: 1})
	}
	cpu := paint.NewCPU()
	if err := cpu.Render(&list, geom.Size{W: width, H: height}, 1); err != nil {
		t.Fatal(err)
	}
	const golden = "testdata/charts.png"
	if os.Getenv("ONEPAGE_M5D_UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0755); err != nil {
			t.Fatal(err)
		}
		var data bytes.Buffer
		if err := png.Encode(&data, cpu.Image()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, data.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
	file, err := os.Open(golden)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	want, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	got := cpu.Image()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("got bounds %v, want %v", got.Bounds(), want.Bounds())
	}
	for y := range height {
		for x := range width {
			if got.At(x, y) != want.At(x, y) {
				t.Fatalf("chart pixels differ at (%d, %d)", x, y)
			}
		}
	}
}
