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
	return m.xml("", nil), nil
}

// Reference identifies the worksheet ranges feeding one series.
type Reference struct {
	Name, Categories, Values string
}

// Referenced serializes a worksheet chart with references and cached values.
func (m Model) Referenced(refs []Reference) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if len(refs) != len(m.Series) {
		return nil, errors.New("图表数据与引用数量不一致")
	}
	return m.xml("", refs), nil
}

func (m Model) xml(externalID string, refs []Reference) []byte {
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
		var ref Reference
		if refs != nil {
			ref = refs[i]
		}
		if series.Name != "" || ref.Name != "" {
			b.WriteString("<c:tx>")
			if ref.Name == "" {
				pointText(&b, series.Name)
			} else {
				cache(&b, "str", ref.Name, []string{series.Name})
			}
			b.WriteString("</c:tx>")
		}
		if len(series.Categories) != 0 {
			b.WriteString("<c:cat>")
			cache(&b, "str", ref.Categories, series.Categories)
			b.WriteString("</c:cat>")
		}
		values := make([]string, len(series.Values))
		for i, value := range series.Values {
			values[i] = strconv.FormatFloat(value, 'g', -1, 64)
		}
		b.WriteString("<c:val>")
		cache(&b, "num", ref.Values, values)
		b.WriteString("</c:val></c:ser>")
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
	b.WriteString("</c:plotArea></c:chart>")
	if externalID != "" {
		b.WriteString(`<c:externalData xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" r:id="`)
		_ = xml.EscapeText(&b, []byte(externalID))
		b.WriteString(`"><c:autoUpdate val="0"/></c:externalData>`)
	}
	b.WriteString("</c:chartSpace>")
	return []byte(b.String())
}

func dataFormula(column string, count int) string {
	return fmt.Sprintf("Data!$%s$2:$%s$%d", column, column, count+1)
}

func cache(b *strings.Builder, kind, formula string, values []string) {
	tag := kind + "Lit"
	if formula != "" {
		b.WriteString("<c:" + kind + "Ref><c:f>")
		_ = xml.EscapeText(b, []byte(formula))
		b.WriteString("</c:f>")
		tag = kind + "Cache"
	}
	b.WriteString("<c:" + tag + ">")
	if kind == "num" {
		b.WriteString("<c:formatCode>General</c:formatCode>")
	}
	fmt.Fprintf(b, `<c:ptCount val="%d"/>`, len(values))
	for i, value := range values {
		fmt.Fprintf(b, `<c:pt idx="%d">`, i)
		pointText(b, value)
		b.WriteString("</c:pt>")
	}
	b.WriteString("</c:" + tag + ">")
	if formula != "" {
		b.WriteString("</c:" + kind + "Ref>")
	}
}

func writeAxis(b *strings.Builder, tag string, id, cross int, pos string) {
	fmt.Fprintf(b, `<c:%s><c:axId val="%d"/><c:scaling><c:orientation val="minMax"/></c:scaling><c:axPos val="%s"/><c:crossAx val="%d"/><c:crosses val="autoZero"/></c:%s>`, tag, id, pos, cross, tag)
}

func pointText(b *strings.Builder, value string) {
	b.WriteString("<c:v>")
	_ = xml.EscapeText(b, []byte(value))
	b.WriteString("</c:v>")
}
