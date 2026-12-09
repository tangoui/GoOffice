package shell

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/chart"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/widget"
)

func (v *pptDocument) insertChart() error {
	model := chart.Model{Kind: chart.Column, Series: []chart.Series{{
		Name: "系列 1", Categories: []string{"一季度", "二季度", "三季度", "四季度"}, Values: []float64{32, 45, 38, 56},
	}}}
	slide := v.current()
	id, err := slide.LinkChart(model)
	if err != nil {
		return err
	}
	o := v.view()
	o.Checkpoint()
	o.Add(&pptx.GraphicFrame{Name: "图表", Xfrm: v.fraction(.15, .22, .70, .62), URI: v.p.ChartNamespace(), RelID: id})
	return nil
}

func (v *pptDocument) chartFrame(id int) *pptx.GraphicFrame {
	frame, ok := v.view().Shape(id).(*pptx.GraphicFrame)
	if !ok || !strings.HasSuffix(frame.URI, "/chart") {
		return nil
	}
	return frame
}

func (v *pptDocument) chartModel(id int) (chart.Model, error) {
	frame := v.chartFrame(id)
	if frame == nil {
		return chart.Model{}, fmt.Errorf("请选择图表")
	}
	data, err := v.p.ChartData(v.current(), frame.RelID)
	if err != nil {
		return chart.Model{}, err
	}
	return chart.Read(data)
}

func (v *pptDocument) setChartModel(id int, model chart.Model) error {
	frame := v.chartFrame(id)
	if frame == nil {
		return fmt.Errorf("图表已不存在")
	}
	relID, err := v.current().LinkChart(model)
	if err != nil {
		return err
	}
	if relID != frame.RelID {
		v.view().Checkpoint()
		frame.RelID = relID
		v.current().Touch()
	}
	return nil
}

func (v *pptDocument) openChartEditor(id int) bool {
	if v.chartFrame(id) == nil {
		return false
	}
	model, err := v.chartModel(id)
	if err != nil {
		widget.Toast(err.Error())
		return true
	}
	v.chartEdit = newChartEditor(model)
	v.chartEditID = id
	return true
}

func (s *Shell) drawPPTChartEditor(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	id := v.chartEditID
	s.drawChartEditor(c, &v.chartEdit, func(model chart.Model) error {
		if err := v.setChartModel(id, model); err != nil {
			return err
		}
		v.changed(tab)
		return nil
	})
}

type chartDataRow struct {
	category, value string
}

type chartDataSeries struct {
	name string
	rows []chartDataRow
}

type chartEditor struct {
	open   bool
	kind   chart.Kind
	series []chartDataSeries
	err    string
}

func newChartEditor(model chart.Model) chartEditor {
	editor := chartEditor{open: true, kind: model.Kind}
	for _, series := range model.Series {
		draft := chartDataSeries{name: series.Name, rows: make([]chartDataRow, max(len(series.Categories), len(series.Values)))}
		for i, value := range series.Values {
			draft.rows[i].value = strconv.FormatFloat(value, 'g', -1, 64)
		}
		for i, category := range series.Categories {
			draft.rows[i].category = category
		}
		editor.series = append(editor.series, draft)
	}
	if len(editor.series) == 0 {
		editor.series = append(editor.series, chartDataSeries{rows: []chartDataRow{{}}})
	}
	return editor
}

func (d *chartEditor) model() (chart.Model, error) {
	var model chart.Model
	model.Kind = d.kind
	for j, series := range d.series {
		result := chart.Series{Name: series.name}
		for i, row := range series.rows {
			if row.category == "" && strings.TrimSpace(row.value) == "" {
				continue
			}
			value, err := strconv.ParseFloat(strings.TrimSpace(row.value), 64)
			if err != nil {
				return chart.Model{}, fmt.Errorf("系列 %d 的第 %d 行需要数值", j+1, i+1)
			}
			result.Categories = append(result.Categories, row.category)
			result.Values = append(result.Values, value)
		}
		model.Series = append(model.Series, result)
	}
	return model, model.Validate()
}

func (s *Shell) drawChartEditor(c *ui.Context, d *chartEditor, apply func(chart.Model) error) {
	widget.Dialog(c, &widget.DialogSpec{Title: "编辑图表数据", Width: 496, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		ui.Column(c, func() {
			ui.Scroll(c, func() {
				for i := range d.series {
					series := &d.series[i]
					field := fmt.Sprintf("系列 %d", i+1)
					ui.Row(c, func() {
						label(c, field, 12, p.Ink2).Layout(layout.W(68))
						ui.Input(c, &series.name).A11yLabel(field).Size(ui.Small).Layout(layout.Grow(1))
					}, layout.Gap(8), layout.Middle())
					ui.Row(c, func() {
						label(c, "类别", 12, p.Ink2).Layout(layout.Grow(2))
						label(c, "数值", 12, p.Ink2).Layout(layout.Grow(1))
					}, layout.Gap(8))
					for j := range series.rows {
						row := &series.rows[j]
						ui.Row(c, func() {
							ui.Input(c, &row.category).A11yLabel(fmt.Sprintf("类别 %d", j+1)).Size(ui.Small).Layout(layout.Grow(2))
							ui.Input(c, &row.value).A11yLabel(fmt.Sprintf("数值 %d", j+1)).Size(ui.Small).Layout(layout.Grow(1))
						}, layout.Gap(8))
					}
					if ui.Button(c, "添加行").Small().Clicked() {
						series.rows = append(series.rows, chartDataRow{})
					}
				}
			}, layout.Gap(5), layout.H(300))
			if d.kind != chart.Pie && ui.Button(c, "添加系列").Small().Clicked() {
				d.series = append(d.series, chartDataSeries{rows: []chartDataRow{{}}})
			}
			if d.err != "" {
				label(c, d.err, 12, p.Err)
			}
		}, layout.Pad(16), layout.Gap(8))
	}, OnOK: func() bool {
		model, err := d.model()
		if err == nil {
			err = apply(model)
		}
		if err != nil {
			d.err = err.Error()
			return false
		}
		return true
	}}, &d.open)
}
