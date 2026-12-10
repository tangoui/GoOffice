package docx

import (
	"fmt"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Document) NewProcessDiagram(labels [3]string) (*Image, error) {
	namespace := smartart.Namespace
	if d.words == strict {
		namespace = smartart.StrictNamespace
	}
	diagram, err := smartart.CreateProcess(d.pkg, d.main.name, d.words.rel, namespace, d.words.draw, labels)
	if err != nil {
		return nil, err
	}
	d.nextDrawing++
	const width, height = 4090000, 660000
	source := fmt.Sprintf(`<w:r xmlns:w="%s" xmlns:wp="%s" xmlns:a="%s" xmlns:dgm="%s" xmlns:r="%s"><w:drawing><wp:inline><wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="SmartArt"/><a:graphic><a:graphicData uri="%s"><dgm:relIds r:dm="%s"/></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		d.words.word, d.words.placement, d.words.draw, namespace, d.words.rel, width, height, d.nextDrawing, namespace, diagram.RelID)
	root, err := xmlx.Parse([]byte(source))
	if err != nil {
		return nil, err
	}
	return &Image{WidthEMU: width, HeightEMU: height, SmartArt: diagram,
		state: nodeState{source: root, part: d.main}}, nil
}

// EditSmartArt returns a replacement inline that can participate in undo history.
func (d *Document) EditSmartArt(old *Image, values []string) (*Image, error) {
	if old == nil || old.SmartArt == nil || old.state.part == nil || old.state.source == nil {
		return nil, fmt.Errorf("SmartArt 已不存在")
	}
	diagram, err := old.SmartArt.Edit(d.pkg, old.state.part.name, d.words.rel, values)
	if err != nil || diagram == old.SmartArt {
		return old, err
	}
	next := *old
	next.SmartArt = diagram
	return &next, nil
}

func (d *Document) writeSmartArt(run *xmlx.Node, diagram *smartart.Diagram) xmlx.Node {
	if run.Is(d.words.draw, "graphicData") {
		out := *run
		diagram.UpdateGraphic(&out, d.words.rel)
		return out
	}
	out := *run
	for i := range run.Children {
		n := &run.Children[i]
		if descendant(n, d.words.draw, "graphicData") != nil {
			dml.ReplaceChild(&out, n, d.writeSmartArt(n, diagram))
		}
	}
	return out
}

// SmartArtTheme reads the document's DrawingML theme when the first diagram is shown.
func (d *Document) SmartArtTheme() *dml.Theme {
	if !d.smartArtThemeLoaded {
		d.smartArtThemeLoaded = true
		for _, rel := range d.pkg.Rels(d.main.name) {
			if !rel.External && strings.HasSuffix(rel.Type, "/theme") {
				if part := d.pkg.Part(opc.Resolve(d.main.name, rel.Target)); part != nil {
					if root, err := xmlx.Parse(part.Data()); err == nil {
						d.smartArtTheme = dml.ReadTheme(root, d.words.draw)
					}
				}
				break
			}
		}
	}
	return d.smartArtTheme
}
