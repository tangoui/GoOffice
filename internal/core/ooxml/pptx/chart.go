package pptx

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"path"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/ooxml/opc"
)

const strictChartNS = "http://purl.oclc.org/ooxml/drawingml/chart"

func (p *Presentation) ChartNamespace() string {
	if p.r == "http://purl.oclc.org/ooxml/officeDocument/relationships" {
		return strictChartNS
	}
	return chart.Namespace
}

// LinkChart attaches an immutable chart revision. The caller assigns the
// returned relationship to its shape after taking an undo checkpoint.
func (s *Slide) LinkChart(model chart.Model) (string, error) {
	if s.pres == nil {
		return "", fmt.Errorf("幻灯片未初始化")
	}
	p := s.pres
	const embeddedID = "rId1"
	doc, book, err := model.Embedded(embeddedID)
	if err != nil {
		return "", err
	}
	if p.ChartNamespace() == strictChartNS {
		doc = bytes.ReplaceAll(doc, []byte(chart.Namespace), []byte(strictChartNS))
		doc = bytes.ReplaceAll(doc, []byte("http://schemas.openxmlformats.org/officeDocument/2006/relationships"), []byte(p.r))
	}
	hash := sha256.Sum256(doc)
	base := path.Dir(p.main)
	name := path.Join(base, "charts", fmt.Sprintf("chart-%x.xml", hash[:12]))
	if p.pkg.Part(name) == nil {
		workbook := path.Join(base, "embeddings", fmt.Sprintf("chart-%x.xlsx", hash[:12]))
		p.pkg.AddPart(workbook, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", book)
		p.pkg.AddPart(name, "application/vnd.openxmlformats-officedocument.drawingml.chart+xml", doc)
		if p.pkg.AddRelationship(name, opc.Rel{ID: embeddedID, Type: p.r + "/package", Target: partTarget(workbook)}) == "" {
			p.pkg.RemovePart(name)
			p.pkg.RemovePart(workbook)
			return "", fmt.Errorf("无法写入图表的嵌入工作簿")
		}
	}
	for _, rel := range p.pkg.Rels(s.part) {
		if !rel.External && rel.Type == p.r+"/chart" && rel.Target == partTarget(name) {
			return rel.ID, nil
		}
	}
	if id := p.pkg.AddRel(s.part, p.r+"/chart", partTarget(name)); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("无法写入幻灯片的图表关系")
}
