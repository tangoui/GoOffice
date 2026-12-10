package pptx

import (
	"context"
	"fmt"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
)

const defaultWidth, defaultHeight = 12192000, 6858000

// DefaultLayoutName is the name stored in OnePage Office's original blank template.
func DefaultLayoutName(kind string) string {
	switch kind {
	case "title":
		return "标题幻灯片"
	case "obj":
		return "标题和内容"
	case "twoObj":
		return "两栏内容"
	case "titleOnly":
		return "仅标题"
	case "blank":
		return "空白"
	case "twoTxTwoObj":
		return "比较"
	}
	return ""
}

// New creates a widescreen presentation with a theme, master and editable layouts.
func New() *Presentation {
	p := &Presentation{pkg: opc.New(), p: pptNS, a: dml.Namespace, r: strings.TrimSuffix(opc.OfficeRel, "/"),
		main: "ppt/presentation.xml", SlideWEMU: defaultWidth, SlideHEMU: defaultHeight, nextSlideID: 255, nextSlidePart: 1, nextNotesPart: 1}
	const masterPart = "ppt/slideMasters/slideMaster1.xml"
	const themePart = "ppt/theme/theme1.xml"
	ns := fmt.Sprintf(`xmlns:p="%s" xmlns:a="%s" xmlns:r="%s"`, p.p, p.a, p.r)
	p.pkg.AddPart(masterPart, pptContentType+"slideMaster+xml", nil)
	master := &Master{PartName: masterPart, Name: "Office"}
	type place struct {
		kind       string
		index      int
		x, y, w, h int
	}
	title := place{"title", 0, 7, 7, 86, 12}
	body := place{"body", 1, 7, 24, 86, 64}
	choices := []struct {
		kind   string
		shapes []place
	}{
		{"title", []place{{"ctrTitle", 0, 10, 32, 80, 18}, {"subTitle", 1, 15, 54, 70, 10}}},
		{"obj", []place{title, body}},
		{"twoObj", []place{title, {"body", 1, 7, 24, 41, 64}, {"body", 2, 52, 24, 41, 64}}},
		{"titleOnly", []place{title}},
		{"blank", nil},
		{"twoTxTwoObj", []place{title, {"subTitle", 1, 7, 22, 41, 8}, {"body", 2, 7, 32, 41, 56}, {"subTitle", 3, 52, 22, 41, 8}, {"body", 4, 52, 32, 41, 56}}},
	}
	var list strings.Builder
	for i, choice := range choices {
		path := fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", i+1)
		name := DefaultLayoutName(choice.kind)
		layout := &Layout{PartName: path, Name: name, Kind: choice.kind, Master: master, SlideStyle: SlideStyle{ShowMasterShapes: true}}
		var shapes strings.Builder
		for j, ph := range choice.shapes {
			size := 2200
			if ph.kind == "title" || ph.kind == "ctrTitle" {
				size = 3600
			}
			fmt.Fprintf(&shapes, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr/><p:nvPr><p:ph type="%s" idx="%d"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:pPr><a:defRPr sz="%d"/></a:pPr><a:endParaRPr sz="%d"/></a:p></p:txBody></p:sp>`,
				j+2, ph.kind, ph.kind, ph.index, ph.x*defaultWidth/100, ph.y*defaultHeight/100, ph.w*defaultWidth/100, ph.h*defaultHeight/100, size, size)
		}
		content := strings.Replace(emptyShapeTree, "<p:cSld>", `<p:cSld name="`+name+`">`, 1)
		content = strings.Replace(content, "</p:spTree>", shapes.String()+"</p:spTree>", 1)
		data := `<p:sldLayout ` + ns + ` type="` + choice.kind + `" preserve="1">` + content + `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
		p.pkg.AddPart(path, pptContentType+"slideLayout+xml", []byte(data))
		p.pkg.AddRel(path, p.r+"/slideMaster", partTarget(masterPart))
		id := p.pkg.AddRel(masterPart, p.r+"/slideLayout", partTarget(path))
		fmt.Fprintf(&list, `<p:sldLayoutId id="%d" r:id="%s"/>`, 2147483649+i, id)
		root, _ := p.readPart(context.Background(), path)
		layout.Shapes = p.readShapes(root.Child(p.p, "cSld").Child(p.p, "spTree"), layout.PartName)
		master.Layouts = append(master.Layouts, layout)
	}
	const mapping = `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`
	data := `<p:sldMaster ` + ns + `>` + emptyShapeTree + mapping + `<p:sldLayoutIdLst>` + list.String() + `</p:sldLayoutIdLst><p:txStyles><p:titleStyle/><p:bodyStyle/><p:otherStyle/></p:txStyles></p:sldMaster>`
	p.pkg.AddPart(masterPart, pptContentType+"slideMaster+xml", []byte(data))
	p.pkg.AddPart(p.main, pptContentType+"presentation.main+xml", nil)
	masterID := p.pkg.AddRel(p.main, p.r+"/slideMaster", partTarget(masterPart))
	main := `<p:presentation ` + ns + `><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="` + masterID + `"/></p:sldMasterIdLst><p:sldIdLst/><p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`
	p.pkg.AddPart(p.main, pptContentType+"presentation.main+xml", []byte(main))
	p.pkg.AddRel("", p.r+"/officeDocument", p.main)
	p.root, _ = p.readPart(context.Background(), p.main)
	p.pkg.AddRel(masterPart, p.r+"/theme", partTarget(themePart))
	p.pkg.AddPart(themePart, "application/vnd.openxmlformats-officedocument.theme+xml", []byte(defaultThemeXML(p.a)))
	root, _ := p.readPart(context.Background(), themePart)
	master.Theme = dml.ReadTheme(root, p.a)
	p.Theme = master.Theme
	p.Masters = []*Master{master}
	p.Layouts = master.Layouts
	p.AddSlide(p.Layouts[4], 0)
	return p
}

func defaultThemeXML(ns string) string {
	var colors strings.Builder
	for _, v := range []struct{ key, value string }{
		{"dk1", "000000"}, {"lt1", "FFFFFF"}, {"dk2", "0E2841"}, {"lt2", "E8E8E8"}, {"accent1", "156082"}, {"accent2", "E97132"},
		{"accent3", "196B24"}, {"accent4", "0F9ED5"}, {"accent5", "A02B93"}, {"accent6", "4EA72E"}, {"hlink", "467886"}, {"folHlink", "96607D"},
	} {
		fmt.Fprintf(&colors, `<a:%s><a:srgbClr val="%s"/></a:%s>`, v.key, v.value, v.key)
	}
	fonts := `<a:latin typeface="Aptos"/><a:ea typeface=""/><a:cs typeface=""/>`
	fill := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	return `<a:theme xmlns:a="` + ns + `" name="Office"><a:themeElements><a:clrScheme name="Office">` + colors.String() +
		`</a:clrScheme><a:fontScheme name="Office"><a:majorFont>` + fonts + `</a:majorFont><a:minorFont>` + fonts +
		`</a:minorFont></a:fontScheme><a:fmtScheme name="Office"><a:fillStyleLst>` + strings.Repeat(fill, 3) +
		`</a:fillStyleLst><a:lnStyleLst>` + strings.Repeat(`<a:ln w="12700">`+fill+`</a:ln>`, 3) +
		`</a:lnStyleLst><a:effectStyleLst>` + strings.Repeat(`<a:effectStyle><a:effectLst/></a:effectStyle>`, 3) +
		`</a:effectStyleLst><a:bgFillStyleLst>` + strings.Repeat(fill, 3) + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
}
