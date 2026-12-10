package pptx

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/ooxml/dml"
)

func TestChartInsertEditRoundTrip(t *testing.T) {
	ctx := context.Background()
	deck := New()
	slide := deck.Slides[0]
	values := chart.Model{Kind: chart.Column, Series: []chart.Series{
		{Name: "销量", Categories: []string{"一季度", "二季度"}, Values: []float64{32, 45}},
	}}
	transform := dml.Xfrm{OffX: 100, OffY: 50, ExtCX: 2000, ExtCY: 1000}
	id, err := slide.LinkChart(values)
	if err != nil {
		t.Fatal(err)
	}
	slide.AddShape(&GraphicFrame{Name: "图表", RelID: id, Xfrm: transform, URI: chart.Namespace})
	file := filepath.Join(t.TempDir(), "chart.pptx")
	if err := deck.Save(ctx, file); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	slide = reopened.Slides[0]
	frame := slide.Shapes[0].(*GraphicFrame)
	original, err := reopened.ChartData(slide, frame.RelID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := chart.Read(original)
	if err != nil || data.Series[0].Values[1] != 45 {
		t.Fatalf("original chart = %#v, %v", data, err)
	}
	oldID := frame.RelID
	data.Series[0].Values[1] = 120
	frame.RelID, err = slide.LinkChart(data)
	if err != nil || frame.RelID == oldID {
		t.Fatalf("link chart = %q, %v", frame.RelID, err)
	}
	slide.Touch()
	stillOld, _ := reopened.ChartData(slide, oldID)
	if !bytes.Equal(original, stillOld) {
		t.Fatal("editing changed the old chart used for undo and duplicates")
	}
	if err := reopened.Save(ctx, file); err != nil {
		t.Fatal(err)
	}
	final, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	slide = final.Slides[0]
	frame = slide.Shapes[0].(*GraphicFrame)
	dataXML, _ := final.ChartData(slide, frame.RelID)
	data, err = chart.Read(dataXML)
	if err != nil || frame.Xfrm != transform || data.Series[0].Values[1] != 120 {
		t.Fatalf("edited chart = %#v, %#v, %v", frame, data, err)
	}
	chartPart := final.related(slide.part, "chart", frame.RelID)
	if len(final.pkg.Rels(chartPart)) != 1 {
		t.Fatal("chart does not reference an embedded workbook")
	}
}
