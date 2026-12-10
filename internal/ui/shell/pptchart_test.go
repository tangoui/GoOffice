package shell

import (
	"testing"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/ui/slideview"
)

func TestPPTChartDoubleClickEditUndo(t *testing.T) {
	view := newPPTDocument(pptx.New())
	if err := view.insertChart(); err != nil {
		t.Fatal(err)
	}
	id := view.view().Selected[0]
	frame := view.view().Frame(id)
	view.pptPress(slideview.Point{X: frame.X + frame.W/2, Y: frame.Y + frame.H/2}, 2, false, 1)
	if !view.chartEdit.open {
		t.Fatal("double-click did not open the chart data editor")
	}
	if err := view.setChartModel(id, chart.Model{Kind: chart.Column, Series: []chart.Series{
		{Categories: []string{"测试"}, Values: []float64{42}},
	}}); err != nil {
		t.Fatal(err)
	}
	edited, err := view.chartModel(id)
	if err != nil || edited.Series[0].Values[0] != 42 {
		t.Fatalf("chart model is %+v, %v", edited, err)
	}
	if !view.view().Undo() {
		t.Fatal("chart edit was not undoable")
	}
	original, err := view.chartModel(id)
	if err != nil || original.Series[0].Values[0] != 32 {
		t.Fatalf("chart was not restored: %+v, %v", original, err)
	}
}
