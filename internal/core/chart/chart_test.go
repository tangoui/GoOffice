package chart

import (
	"reflect"
	"strings"
	"testing"
)

func TestReadSparseChartCaches(t *testing.T) {
	data := []byte(`<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart><c:plotArea><c:barChart><c:barDir val="col"/><c:ser>
<c:tx><c:v>营业额</c:v></c:tx>
<c:cat><c:numRef><c:f>Sheet1!$A$2:$A$4</c:f><c:numCache><c:pt idx="2"><c:v>2026</c:v></c:pt><c:pt idx="0"><c:v>2024</c:v></c:pt></c:numCache></c:numRef></c:cat>
<c:val><c:numLit><c:pt idx="2"><c:v>-5</c:v></c:pt><c:pt idx="0"><c:v>10</c:v></c:pt></c:numLit></c:val>
</c:ser></c:barChart></c:plotArea></c:chart></c:chartSpace>`)
	got, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	want := Model{Kind: Column, Series: []Series{{Name: "营业额", Categories: []string{"2024", "", "2026"}, Values: []float64{10, 0, -5}}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read %#v, want %#v", got, want)
	}
}

func TestChartDataRoundTrip(t *testing.T) {
	model := Model{Kind: Line, Series: []Series{
		{Name: "北区 & 南区", Categories: []string{"一季度", "二季度"}, Values: []float64{0, -12.5}},
		{Name: "东区", Categories: []string{"一季度", "二季度"}, Values: []float64{3, 7}},
	}}
	data, err := model.XML()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Read(data)
	if err != nil || !reflect.DeepEqual(got, model) {
		t.Fatalf("read %#v, %v", got, err)
	}
	if !strings.Contains(string(data), "catAx") || !strings.Contains(string(data), "valAx") {
		t.Fatal("line chart needs category and value axes")
	}
}
