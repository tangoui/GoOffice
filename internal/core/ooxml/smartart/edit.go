package smartart

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

func (d *Diagram) UpdateGraphic(graphic *xmlx.Node, relNS string) {
	old := References(graphic)
	if old == nil && d.template == "" {
		return
	}
	ref := dml.Element(graphic, old, d.diagramNS, "dgm", "relIds")
	if ref.Get(relNS, "dm") != d.RelID {
		ref.SetAttr(relNS, "r", "dm", d.RelID)
	}
	if d.template != "" {
		ref.SetAttr(relNS, "r", "lo", d.layoutID)
		ref.SetAttr(relNS, "r", "qs", d.styleID)
		ref.SetAttr(relNS, "r", "cs", d.colorID)
	}
	if ref.Get(relNS, "dr") != "" && d.drawingRel.ID != "" && d.drawingOwner != d.dataPart {
		ref.SetAttr(relNS, "r", "dr", d.drawingRel.ID)
	}
	dml.ReplaceChild(graphic, old, ref)
}

// Edit links a new version so undo and other objects that share these parts
// can still use the original data and drawing.
func (d *Diagram) Edit(pkg *opc.Package, owner, relNS string, values []string) (*Diagram, error) {
	if d == nil || len(values) != len(d.labels) {
		return nil, fmt.Errorf("SmartArt 文字项目已变更")
	}
	type replacement struct{ before, after string }
	changes := map[string]replacement{}
	for i, item := range d.labels {
		value := strings.ReplaceAll(strings.ReplaceAll(values[i], "\r\n", "\n"), "\r", "\n")
		if item.text != value {
			changes[item.id] = replacement{item.text, value}
		}
	}
	if len(changes) == 0 {
		return d, nil
	}

	next := *d
	points := d.data.Child(d.diagramNS, "ptLst")
	pointList := *points
	pointList.Children = slices.Clone(points.Children)
	for i := range pointList.Children {
		point := &pointList.Children[i]
		if !point.Is(d.diagramNS, "pt") {
			continue
		}
		change, ok := changes[point.Get("", "modelId")]
		if !ok {
			continue
		}
		old := point.Child(d.diagramNS, "t")
		body := dml.Element(point, old, d.diagramNS, "dgm", "t")
		fresh := changeText(&body, d.a, change.after)
		if old == nil {
			dml.InsertBefore(point, fresh, func(n *xmlx.Node) bool { return n.Is(d.diagramNS, "extLst") })
		} else {
			dml.ReplaceChild(point, old, fresh)
		}
	}
	data := *d.data
	dml.ReplaceChild(&data, points, pointList)
	next.data = &data
	if d.drawing != nil {
		root := *d.drawing
		tree := root.Child(drawingNS, "spTree")
		if tree != nil {
			fresh := rewriteDrawing(tree, func(shape *xmlx.Node) {
				body := shape.Child(drawingNS, "txBody")
				if body == nil {
					return
				}
				id := shape.Get("", "modelId")
				association := d.presentationIDs[id]
				if association == "" {
					association = id
				}
				before := dml.ReadText(body, d.a)
				if change, ok := changes[association]; ok && before.PlainText() == change.before {
					dml.ReplaceChild(shape, body, changeText(body, d.a, change.after))
					return
				}
				// Shared boxes can contain several data nodes, one per paragraph.
				// Follow the data hierarchy and keep repeated labels in source order.
				var candidates []label
				for _, item := range d.labels {
					if d.below(item.id, association) && item.text != "" {
						candidates = append(candidates, item)
					}
				}
				var paras []dml.Para
				for i := 0; i < len(before.Paras); {
					var matched bool
					for j, item := range candidates {
						lines := strings.Split(item.text, "\n")
						if !matchParagraphs(before.Paras[i:], lines) {
							continue
						}
						old := before.Paras[i : i+len(lines)]
						if change, ok := changes[item.id]; ok {
							paras = append(paras, replaceParagraphs(old, change.after)...)
						} else {
							paras = append(paras, old...)
						}
						candidates = candidates[j+1:]
						i += len(lines)
						matched = true
						break
					}
					if !matched {
						paras = append(paras, before.Paras[i])
						i++
					}
				}
				before.Paras = paras
				dml.ReplaceChild(shape, body, dml.WriteText(body, d.a, before))
			})
			dml.ReplaceChild(&root, tree, fresh)
		}
		next.drawing = &root
	}
	if err := next.link(pkg, owner, relNS); err != nil {
		return nil, err
	}
	next.labels = nil
	next.index()
	return &next, nil
}

func rewriteDrawing(tree *xmlx.Node, edit func(*xmlx.Node)) xmlx.Node {
	out := *tree
	out.Children = slices.Clone(tree.Children)
	for i := range out.Children {
		child := &out.Children[i]
		switch {
		case child.Is(drawingNS, "sp"), child.Is(drawingNS, "cxnSp"):
			edit(child)
		case child.Is(drawingNS, "grpSp"):
			*child = rewriteDrawing(child, edit)
		}
	}
	return out
}

func changeText(body *xmlx.Node, ns, value string) xmlx.Node {
	text := dml.ReadText(body, ns)
	text.Paras = replaceParagraphs(text.Paras, value)
	return dml.WriteText(body, ns, text)
}

func matchParagraphs(paragraphs []dml.Para, lines []string) bool {
	if len(paragraphs) < len(lines) {
		return false
	}
	for i, line := range lines {
		if (&dml.TextBody{Paras: paragraphs[i : i+1]}).PlainText() != line {
			return false
		}
	}
	return true
}

func replaceParagraphs(old []dml.Para, text string) []dml.Para {
	lines := strings.Split(text, "\n")
	out := make([]dml.Para, len(lines))
	for i, line := range lines {
		if len(old) != 0 {
			out[i] = old[min(i, len(old)-1)]
		}
		if i < len(old) && matchParagraphs(old[i:i+1], lines[i:i+1]) {
			continue
		}
		var runs []dml.Run
		for _, run := range out[i].Runs {
			if run.Kind == "" || run.Kind == "r" {
				runs = append(runs, run)
			}
		}
		if len(runs) == 0 {
			runs = append(runs, dml.Run{})
		}
		out[i].Runs = replaceRuns(runs, line)
	}
	return out
}

func replaceRuns(runs []dml.Run, value string) []dml.Run {
	var old strings.Builder
	for _, run := range runs {
		old.WriteString(run.Text)
	}
	before, after := []rune(old.String()), []rune(value)
	prefix, suffix := 0, 0
	for prefix < min(len(before), len(after)) && before[prefix] == after[prefix] {
		prefix++
	}
	for suffix < min(len(before), len(after))-prefix && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	oldEnd, newEnd := len(before)-suffix, len(after)-suffix
	offset := 0
	for i := range runs {
		next := offset + len([]rune(runs[i].Text))
		switch {
		case next < prefix || next == prefix && i < len(runs)-1:
		case offset >= oldEnd && offset > prefix:
		default:
			var text strings.Builder
			if offset < prefix {
				text.WriteString(string(before[offset:prefix]))
			}
			if offset <= prefix {
				text.WriteString(string(after[prefix:newEnd]))
			}
			if next > oldEnd {
				text.WriteString(string(before[max(offset, oldEnd):next]))
			}
			runs[i].Text = text.String()
		}
		offset = next
	}
	return runs
}

func (d *Diagram) link(pkg *opc.Package, owner, relNS string) error {
	if pkg.Part(owner) == nil {
		return fmt.Errorf("SmartArt 找不到所属部件")
	}
	oldData, oldDrawing := d.dataPart, d.drawingPart
	dataName := newPartName(pkg, oldData, "data")
	hasDrawing := d.drawing != nil
	var cacheName, hostID string
	if hasDrawing {
		cacheName = newPartName(pkg, oldDrawing, "drawing")
		if d.drawingOwner != oldData {
			// Reserve the drawing relationship before encoding the data extension.
			drawingBytes, err := encode(d.drawing)
			if err != nil {
				return err
			}
			pkg.AddPart(cacheName, pkg.Part(oldDrawing).ContentType, drawingBytes)
			hostID = pkg.AddRel(owner, d.drawingRel.Type, partTarget(cacheName))
			if hostID == "" {
				pkg.RemovePart(cacheName)
				return fmt.Errorf("无法保存 SmartArt 绘图关系")
			}
			d.updateDrawingLink(hostID)
		}
	}
	dataBytes, err := encode(d.data)
	if err != nil {
		if hostID != "" {
			pkg.RemovePart(cacheName)
		}
		return err
	}
	if hasDrawing && hostID == "" {
		drawingBytes, err := encode(d.drawing)
		if err != nil {
			return err
		}
		pkg.AddPart(cacheName, pkg.Part(oldDrawing).ContentType, drawingBytes)
	}
	pkg.AddPart(dataName, pkg.Part(oldData).ContentType, dataBytes)
	newID := pkg.AddRel(owner, relNS+"/diagramData", partTarget(dataName))
	if newID == "" {
		pkg.RemovePart(dataName)
		if hasDrawing {
			pkg.RemovePart(cacheName)
		}
		return fmt.Errorf("无法保存 SmartArt 数据关系")
	}
	if hasDrawing {
		copyRels(pkg, oldDrawing, cacheName, "", "")
	}
	copyRels(pkg, oldData, dataName, oldDrawing, cacheName)
	d.RelID, d.dataPart, d.drawingPart = newID, dataName, cacheName
	if hostID != "" {
		d.drawingRel.ID = hostID
		d.drawingOwner = owner
	} else {
		d.drawingOwner = dataName
	}
	return nil
}

func (d *Diagram) updateDrawingLink(id string) {
	old := d.data.Child(d.diagramNS, "extLst")
	for _, ext := range old.Elements(d.a, "ext") {
		if meta := ext.Child(drawingNS, "dataModelExt"); meta != nil {
			m, e, list := *meta, *ext, *old
			m.SetAttr("", "", "relId", id)
			dml.ReplaceChild(&e, meta, m)
			dml.ReplaceChild(&list, ext, e)
			dml.ReplaceChild(d.data, old, list)
			return
		}
	}
}

func newPartName(pkg *opc.Package, original, stem string) string {
	folder := path.Dir(original)
	for i := 1; ; i++ {
		name := path.Join(folder, fmt.Sprintf("%s-onepage-office%d.xml", stem, i))
		if pkg.Part(name) == nil && name != original {
			return name
		}
	}
}

func partTarget(name string) string { return (&url.URL{Path: "/" + name}).EscapedPath() }

func copyRels(pkg *opc.Package, from, to, oldTarget, newTarget string) {
	for _, rel := range pkg.Rels(from) {
		if !rel.External && newTarget != "" && opc.Resolve(from, rel.Target) == oldTarget {
			rel.Target = partTarget(newTarget)
		}
		pkg.AddRelationship(to, rel)
	}
}

func encode(root *xmlx.Node) ([]byte, error) {
	var b bytes.Buffer
	err := root.Encode(&b)
	return b.Bytes(), err
}
