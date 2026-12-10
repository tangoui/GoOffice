package docx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) writeImage(parent *xmlx.Node, image *Image) xmlx.Node {
	run := d.node(parent, "r")
	drawing := d.node(&run, "drawing")
	wp, a := d.words.placement, d.words.draw
	pic := "http://schemas.openxmlformats.org/drawingml/2006/picture"
	if d.words == strict {
		pic = "http://purl.oclc.org/ooxml/drawingml/picture"
	}
	if image.drawingID == 0 {
		d.nextDrawing++
		image.drawingID = d.nextDrawing
	}
	var rel bytes.Buffer
	_ = xml.EscapeText(&rel, []byte(image.RelID))
	extent := fmt.Sprintf(`<wp:extent cx="%d" cy="%d"/>`, image.WidthEMU, image.HeightEMU)
	const graphic = `<wp:docPr id="%d" name="Picture %d"/><a:graphic><a:graphicData uri="%s"><pic:pic>
<pic:nvPicPr><pic:cNvPr id="0" name="Picture"/><pic:cNvPicPr/></pic:nvPicPr>
<pic:blipFill><a:blip r:embed="%s"/>%s<a:stretch><a:fillRect/></a:stretch></pic:blipFill>
<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>%s</pic:spPr>
</pic:pic></a:graphicData></a:graphic>`
	border := ""
	if image.Border {
		border = `<a:ln w="12700"><a:solidFill><a:srgbClr val="334155"/></a:solidFill></a:ln>`
	}
	crop := ""
	if c := image.Crop; c != [4]int{} {
		crop = fmt.Sprintf(`<a:srcRect l="%d" t="%d" r="%d" b="%d"/>`, c[0], c[1], c[2], c[3])
	}
	body := fmt.Sprintf(graphic, image.drawingID, image.drawingID, pic, rel.String(), crop, image.WidthEMU, image.HeightEMU, border)
	ns := fmt.Sprintf(` xmlns:wp="%s" xmlns:a="%s" xmlns:pic="%s" xmlns:r="%s"`, wp, a, pic, d.words.rel)
	data := "<wp:inline" + ns + ">" + extent + body + "</wp:inline>"
	if image.Floating {
		const anchor = `<wp:anchor%s simplePos="0" relativeHeight="1" behindDoc="%s" locked="0" layoutInCell="1" allowOverlap="1">
<wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="column"><wp:posOffset>%d</wp:posOffset></wp:positionH>
<wp:positionV relativeFrom="paragraph"><wp:posOffset>%d</wp:posOffset></wp:positionV>%s%s%s</wp:anchor>`
		behind := "0"
		if image.Wrap == "behind" {
			behind = "1"
		}
		wrap := "<wp:wrapNone/>"
		switch image.Wrap {
		case "square":
			wrap = `<wp:wrapSquare wrapText="bothSides"/>`
		case "topBottom":
			wrap = "<wp:wrapTopAndBottom/>"
		case "tight":
			wrap = writeImageContour(image.Contour)
		}
		data = fmt.Sprintf(anchor, ns, behind, image.OffsetXEMU, image.OffsetYEMU, extent, wrap, body)
	}
	placement, err := xmlx.Parse([]byte(data))
	if err != nil {
		panic("invalid DrawingML template: " + err.Error())
	}
	drawing.Children = append(drawing.Children, *placement)
	run.Children = append(run.Children, drawing)
	return run
}

func writeImageContour(points []ImagePoint) string {
	if len(points) < 3 {
		points = []ImagePoint{{0, 0}, {21600, 0}, {21600, 21600}, {0, 21600}}
	}
	var out strings.Builder
	out.WriteString(`<wp:wrapTight wrapText="bothSides"><wp:wrapPolygon edited="1">`)
	fmt.Fprintf(&out, `<wp:start x="%d" y="%d"/>`, points[0].X, points[0].Y)
	for _, point := range points[1:] {
		fmt.Fprintf(&out, `<wp:lineTo x="%d" y="%d"/>`, point.X, point.Y)
	}
	fmt.Fprintf(&out, `<wp:lineTo x="%d" y="%d"/>`, points[0].X, points[0].Y)
	out.WriteString(`</wp:wrapPolygon></wp:wrapTight>`)
	return out.String()
}
