package chart

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func (m Model) Validate() error {
	if m.Kind.element() == "" {
		return ErrUnsupported
	}
	if len(m.Series) == 0 {
		return errors.New("图表至少需要一个数据系列")
	}
	if m.Kind == Pie && len(m.Series) != 1 {
		return errors.New("饼图只支持一个数据系列")
	}
	for _, series := range m.Series {
		if len(series.Values) == 0 {
			return errors.New("每个数据系列至少需要一个数值")
		}
		for _, value := range series.Values {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return errors.New("图表数值必须为有限数字")
			}
		}
	}
	return nil
}

// XML serializes a standalone chart with literal categories and values.
func (m Model) XML() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<c:chartSpace xmlns:c="` + Namespace + `"><c:chart><c:plotArea><c:layout/>`)
	name := m.Kind.element()
	b.WriteString("<c:" + name + ">")
	switch m.Kind {
	case Bar:
		b.WriteString(`<c:barDir val="bar"/><c:grouping val="clustered"/>`)
	case Column:
		b.WriteString(`<c:barDir val="col"/><c:grouping val="clustered"/>`)
	case Line:
		b.WriteString(`<c:grouping val="standard"/>`)
	case Pie, Doughnut:
		b.WriteString(`<c:varyColors val="1"/>`)
	}
	for i, series := range m.Series {
		fmt.Fprintf(&b, `<c:ser><c:idx val="%d"/><c:order val="%d"/>`, i, i)
		if series.Name != "" {
			b.WriteString("<c:tx>")
			pointText(&b, series.Name)
			b.WriteString("</c:tx>")
		}
		if len(series.Categories) != 0 {
			fmt.Fprintf(&b, `<c:cat><c:strLit><c:ptCount val="%d"/>`, len(series.Categories))
			for i, category := range series.Categories {
				fmt.Fprintf(&b, `<c:pt idx="%d">`, i)
				pointText(&b, category)
				b.WriteString("</c:pt>")
			}
			b.WriteString("</c:strLit></c:cat>")
		}
		fmt.Fprintf(&b, `<c:val><c:numLit><c:formatCode>General</c:formatCode><c:ptCount val="%d"/>`, len(series.Values))
		for i, value := range series.Values {
			fmt.Fprintf(&b, `<c:pt idx="%d"><c:v>%s</c:v></c:pt>`, i, strconv.FormatFloat(value, 'g', -1, 64))
		}
		b.WriteString("</c:numLit></c:val></c:ser>")
	}
	axes := m.Kind == Bar || m.Kind == Column || m.Kind == Line
	if axes {
		b.WriteString(`<c:axId val="100"/><c:axId val="101"/>`)
	}
	if m.Kind == Doughnut {
		b.WriteString(`<c:holeSize val="50"/>`)
	}
	b.WriteString("</c:" + name + ">")
	if axes {
		catPos, valPos := "b", "l"
		if m.Kind == Bar {
			catPos, valPos = valPos, catPos
		}
		writeAxis(&b, "catAx", 100, 101, catPos)
		writeAxis(&b, "valAx", 101, 100, valPos)
	}
	b.WriteString("</c:plotArea></c:chart></c:chartSpace>")
	return []byte(b.String()), nil
}

func writeAxis(b *strings.Builder, tag string, id, cross int, pos string) {
	fmt.Fprintf(b, `<c:%s><c:axId val="%d"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:axPos val="%s"/><c:crossAx val="%d"/><c:crosses val="autoZero"/></c:%s>`, tag, id, pos, cross, tag)
}

func pointText(b *strings.Builder, value string) {
	b.WriteString("<c:v>")
	_ = xml.EscapeText(b, []byte(value))
	b.WriteString("</c:v>")
}
