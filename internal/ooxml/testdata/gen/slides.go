package main

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	pptCT      = ct + "presentationml."
	p14NS      = ` xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main"`
	chartNS    = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	groupProps = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`
)

func slides(extended bool) fixture {
	f := newFixture()
	f.rels("_rels/.rels", rel{"rId1", "officeDocument", "ppt/presentation.xml"})
	f.part("ppt/presentation.xml", pptCT+"presentation.main+xml", `<p:presentation`+pptNS+rNS+`>
<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rIdMaster"/></p:sldMasterIdLst>
<p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/><p:sldId id="258" r:id="rId3"/></p:sldIdLst>
<p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`)
	f.rels("ppt/_rels/presentation.xml.rels", rel{"rIdMaster", "slideMaster", "slideMasters/slideMaster1.xml"},
		rel{"rId1", "slide", "slides/slide1.xml"}, rel{"rId2", "slide", "slides/slide2.xml"}, rel{"rId3", "slide", "slides/slide3.xml"})
	const clrMap = `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`
	f.part("ppt/slideMasters/slideMaster1.xml", pptCT+"slideMaster+xml",
		`<p:sldMaster`+pptNS+drawNS+rNS+`>`+slideContent("Office Master", "")+clrMap+`<p:sldLayoutIdLst>
<p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/></p:sldLayoutIdLst></p:sldMaster>`)
	f.rels("ppt/slideMasters/_rels/slideMaster1.xml.rels", rel{"rId1", "slideLayout", "../slideLayouts/slideLayout1.xml"},
		rel{"rId2", "slideLayout", "../slideLayouts/slideLayout2.xml"}, rel{"rIdTheme", "theme", "../theme/theme1.xml"})
	for i, layout := range []string{"title", "obj"} {
		n := strconv.Itoa(i + 1)
		f.part("ppt/slideLayouts/slideLayout"+n+".xml", pptCT+"slideLayout+xml",
			`<p:sldLayout`+pptNS+drawNS+` type="`+layout+`">`+slideContent(layout, slideTitle("Title"))+`</p:sldLayout>`)
		f.rels("ppt/slideLayouts/_rels/slideLayout"+n+".xml.rels", rel{"rIdMaster", "slideMaster", "../slideMasters/slideMaster1.xml"})
	}
	f.part("ppt/theme/theme1.xml", ct+"theme+xml", themeXML())
	f.files["ppt/media/pixel.png"] = pixel
	chart := ""
	if extended {
		chart = `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Chart"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="914400" cy="914400"/></p:xfrm><a:graphic>
<a:graphicData uri="` + chartNS + `"><c:chart xmlns:c="` + chartNS + `" r:id="rIdChart"/></a:graphicData></a:graphic></p:graphicFrame>`
		f.part("ppt/charts/chart1.xml", ct+"drawingml.chart+xml", `<c:chartSpace xmlns:c="`+chartNS+`"><c:chart><c:plotArea><c:pieChart><c:ser><c:idx val="0"/><c:order val="0"/><c:val><c:numLit><c:ptCount val="1"/><c:pt idx="0"><c:v>42</c:v></c:pt></c:numLit></c:val></c:ser></c:pieChart></c:plotArea></c:chart></c:chartSpace>`)
	}
	const timing = `<p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" restart="never" nodeType="tmRoot"><p:childTnLst><p:seq concurrent="1" nextAc="seek"><p:cTn id="2" dur="indefinite" nodeType="mainSeq"><p:childTnLst><p:par><p:cTn id="3" presetID="1" presetClass="entr" presetSubtype="0" fill="hold" nodeType="clickEffect"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst><p:animEffect transition="in" filter="fade"><p:cBhvr><p:cTn id="4" dur="500"/><p:tgtEl><p:spTgt spid="2"/></p:tgtEl></p:cBhvr></p:animEffect></p:childTnLst></p:cTn></p:par></p:childTnLst></p:cTn></p:seq></p:childTnLst></p:cTn></p:par></p:tnLst></p:timing>`
	for i, slide := range []struct{ shapes, after string }{
		{slideTitle("Quarterly update") + slidePicture() + chart, `<p:transition spd="med"><p:fade/></p:transition>` + timing},
		{slideShape(2, "Rectangle", "rect", 1800000, `<a:p><a:r><a:t>First paragraph</a:t></a:r></a:p><a:p><a:pPr lvl="1"><a:buChar char="•"/></a:pPr><a:r><a:rPr sz="2400" b="1" i="1" u="sng"><a:solidFill><a:srgbClr val="336699"/></a:solidFill><a:latin typeface="Aptos"/></a:rPr><a:t>Indented bullet</a:t></a:r></a:p>`) + slideShape(3, "Ellipse", "ellipse", 0, ""), ""},
		{slideTable(), ""},
	} {
		n := strconv.Itoa(i + 1)
		extra := ""
		links := []rel{{"rIdLayout", "slideLayout", "../slideLayouts/slideLayout2.xml"}}
		if i == 0 {
			links = []rel{{"rIdLayout", "slideLayout", "../slideLayouts/slideLayout1.xml"},
				{"rIdNotes", "notesSlide", "../notesSlides/notesSlide1.xml"}, {"rIdImage", "image", "../media/pixel.png"}}
			if extended {
				extra = mcNS + p14NS + ` mc:Ignorable="p14"`
				slide.after += `<p:extLst><p:ext uri="{BB962C8B-B14F-4D97-AF65-F5344CB8AC3E}"><p14:creationId val="12345"/></p:ext></p:extLst>`
				links = append(links, rel{"rIdChart", "chart", "../charts/chart1.xml"})
			}
		}
		f.part("ppt/slides/slide"+n+".xml", pptCT+"slide+xml", `<p:sld`+pptNS+drawNS+rNS+extra+`>`+slideContent("", slide.shapes)+slide.after+`</p:sld>`)
		f.rels("ppt/slides/_rels/slide"+n+".xml.rels", links...)
	}
	f.part("ppt/notesSlides/notesSlide1.xml", pptCT+"notesSlide+xml",
		`<p:notes`+pptNS+drawNS+`>`+slideContent("", strings.Replace(slideTitle("Speaker notes for slide 1"), `type="title"`, `type="body"`, 1))+`</p:notes>`)
	f.rels("ppt/notesSlides/_rels/notesSlide1.xml.rels", rel{"rIdSlide", "slide", "../slides/slide1.xml"})
	return f
}

func slideContent(name, shapes string) string {
	return `<p:cSld name="` + name + `"><p:spTree>` + groupProps + shapes + `</p:spTree></p:cSld>`
}

func slideTitle(text string) string {
	return strings.Replace(slideShape(2, "Title", "", 0, `<a:p><a:r><a:t>`+text+`</a:t></a:r></a:p>`),
		"<p:nvPr/>", `<p:nvPr><p:ph type="title"/></p:nvPr>`, 1)
}

func slideShape(id int, name, geom string, rot int, paras string) string {
	text := ""
	if paras != "" {
		text = `<p:txBody><a:bodyPr/><a:lstStyle/>` + paras + `</p:txBody>`
	}
	props := "<p:spPr/>"
	if geom != "" {
		props = fmt.Sprintf(`<p:spPr><a:xfrm rot="%d"><a:off x="914400" y="457200"/><a:ext cx="1828800" cy="914400"/></a:xfrm><a:prstGeom prst="%s"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="12700"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln></p:spPr>`, rot, geom)
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>%s%s</p:sp>`, id, name, props, text)
}

func slidePicture() string {
	return `<p:pic><p:nvPicPr><p:cNvPr id="3" name="Picture"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr>
<p:blipFill><a:blip r:embed="rIdImage"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>
<p:spPr><a:xfrm><a:off x="2000000" y="3000000"/><a:ext cx="914400" cy="914400"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
}

func slideTable() string {
	cell := func(text string) string {
		return `<a:tc><a:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>` + text + `</a:t></a:r></a:p></a:txBody><a:tcPr/></a:tc>`
	}
	return `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="Table"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="3657600" cy="914400"/></p:xfrm><a:graphic>
<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr/><a:tblGrid><a:gridCol w="1828800"/><a:gridCol w="1828800"/></a:tblGrid>
<a:tr h="457200">` + cell("A") + cell("B") + `</a:tr><a:tr h="457200">` + cell("C") + cell("D") + `</a:tr></a:tbl></a:graphicData></a:graphic></p:graphicFrame>`
}

func themeXML() string {
	var scheme strings.Builder
	keys := []string{"dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}
	values := []string{"000000", "FFFFFF", "223344", "EEEEEE", "336699", "779955", "FF9900", "993366", "28A4CB", "8844AA", "0000FF", "800080"}
	for i, k := range keys {
		fmt.Fprintf(&scheme, `<a:%s><a:srgbClr val="%s"/></a:%s>`, k, values[i], k)
	}
	const fonts = `<a:latin typeface="Aptos"/><a:ea typeface=""/><a:cs typeface=""/>`
	const fill = `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	return `<a:theme` + drawNS + ` name="Fixture"><a:themeElements><a:clrScheme name="Fixture">` + scheme.String() +
		`</a:clrScheme><a:fontScheme name="Fixture"><a:majorFont>` + fonts + `</a:majorFont><a:minorFont>` + fonts + `</a:minorFont></a:fontScheme><a:fmtScheme name="Fixture"><a:fillStyleLst>` +
		strings.Repeat(fill, 3) + `</a:fillStyleLst><a:lnStyleLst>` + strings.Repeat(`<a:ln w="12700">`+fill+`</a:ln>`, 3) +
		`</a:lnStyleLst><a:effectStyleLst>` + strings.Repeat(`<a:effectStyle><a:effectLst/></a:effectStyle>`, 3) + `</a:effectStyleLst><a:bgFillStyleLst>` +
		strings.Repeat(fill, 3) + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
}
