package smartart

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

// CreateProcess adds an editable three-step process with a DrawingML cache.
func CreateProcess(pkg *opc.Package, owner, relNS, diagramNS, drawingML string, labels [3]string) (*Diagram, error) {
	dir := path.Join(path.Dir(owner), "diagrams")
	var data, drawing string
	for i := 1; ; i++ {
		data = path.Join(dir, fmt.Sprintf("data%d.xml", i))
		drawing = path.Join(dir, fmt.Sprintf("drawing%d.xml", i))
		if pkg.Part(data) == nil && pkg.Part(drawing) == nil {
			break
		}
	}
	var pts, connections, shapes bytes.Buffer
	pts.WriteString(`<dgm:pt modelId="root" type="doc"/>`)
	colors := [3]string{"2563EB", "0369A1", "0F766E"}
	for i, label := range labels {
		var escaped bytes.Buffer
		_ = xml.EscapeText(&escaped, []byte(label))
		content := `<a:bodyPr anchor="ctr"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="1200"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>` + escaped.String() + `</a:t></a:r></a:p>`
		fmt.Fprintf(&pts, `<dgm:pt modelId="step%d"><dgm:t>%s</dgm:t></dgm:pt><dgm:pt modelId="shape%d" type="pres"><dgm:prSet presAssocID="step%d"/></dgm:pt>`, i, content, i, i)
		fmt.Fprintf(&connections, `<dgm:cxn modelId="order%d" type="parOf" srcId="root" destId="step%d" srcOrd="%d" destOrd="0"/><dgm:cxn modelId="map%d" type="presOf" srcId="step%d" destId="shape%d" srcOrd="0" destOrd="0"/>`, i, i, i, i, i, i)
		fmt.Fprintf(&shapes, `<dsp:sp modelId="shape%d"><dsp:spPr><a:xfrm><a:off x="%d" y="0"/><a:ext cx="1150000" cy="660000"/></a:xfrm><a:prstGeom prst="roundRect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="%s"/></a:solidFill></dsp:spPr><dsp:txBody>%s</dsp:txBody></dsp:sp>`, i, i*1470000, colors[i], content)
		if i < len(labels)-1 {
			fmt.Fprintf(&shapes, `<dsp:sp modelId="arrow%d"><dsp:spPr><a:xfrm><a:off x="%d" y="255000"/><a:ext cx="260000" cy="150000"/></a:xfrm><a:prstGeom prst="rightArrow"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="64748B"/></a:solidFill></dsp:spPr></dsp:sp>`, i, i*1470000+1180000)
		}
	}
	model := fmt.Sprintf(`<dgm:dataModel xmlns:dgm="%s" xmlns:dsp="%s" xmlns:a="%s"><dgm:ptLst>%s</dgm:ptLst><dgm:cxnLst>%s</dgm:cxnLst><dgm:bg/><dgm:whole/><dgm:extLst><a:ext uri="http://schemas.microsoft.com/office/drawing/2008/diagram"><dsp:dataModelExt relId="rIdDrawing"/></a:ext></dgm:extLst></dgm:dataModel>`, diagramNS, drawingNS, drawingML, pts.String(), connections.String())
	cache := fmt.Sprintf(`<dsp:drawing xmlns:dsp="%s" xmlns:a="%s"><dsp:spTree><dsp:nvGrpSpPr/><dsp:grpSpPr/>%s</dsp:spTree></dsp:drawing>`, drawingNS, drawingML, shapes.String())
	pkg.AddPart(data, "application/vnd.openxmlformats-officedocument.drawingml.diagramData+xml", []byte(model))
	pkg.AddPart(drawing, "application/vnd.ms-office.drawingml.diagramDrawing+xml", []byte(cache))
	pkg.AddRelationship(data, opc.Rel{ID: "rIdDrawing", Type: "http://schemas.microsoft.com/office/2007/relationships/diagramDrawing", Target: path.Base(drawing)})
	id := pkg.AddRel(owner, relNS+"/diagramData", "/"+data)
	ref := xmlx.NewElement(nil, diagramNS, "dgm", "relIds")
	ref.SetAttr(relNS, "r", "dm", id)
	diagram := Read(pkg, owner, relNS, &ref)
	if diagram == nil {
		pkg.RemovePart(data)
		pkg.RemovePart(drawing)
		return nil, fmt.Errorf("unable to create process diagram")
	}
	return diagram, nil
}
