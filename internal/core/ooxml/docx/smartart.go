package docx

import (
	"fmt"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/core/ooxml/xmlx"
)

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
