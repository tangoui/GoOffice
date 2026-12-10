package pptx

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

const slideJumpAction = "ppaction://hlinksldjump"

func (s *Slide) SetShapeHyperlink(shape *SpShape, target string) error {
	target = strings.TrimSpace(target)
	if !validPresentationURL(target) {
		return fmt.Errorf("invalid presentation hyperlink")
	}
	return s.setShapeLink(shape, target, true)
}

func validPresentationURL(target string) bool {
	address, err := url.Parse(target)
	return err == nil && ((address.Scheme == "https" || address.Scheme == "http") && address.Hostname() != "" ||
		address.Scheme == "mailto" && address.Opaque != "")
}

func (s *Slide) SetShapeSlideLink(shape *SpShape, target *Slide) error {
	if s.pres == nil || target == nil || !slices.Contains(s.pres.Slides, target) {
		return fmt.Errorf("invalid slide link")
	}
	return s.setShapeLink(shape, partTarget(target.part), false)
}

func (s *Slide) setShapeLink(shape *SpShape, target string, external bool) error {
	if s.pres == nil || shape == nil {
		return fmt.Errorf("uninitialized shape or slide")
	}
	p := s.pres
	kind, action := "/hyperlink", ""
	if !external {
		kind, action = "/slide", slideJumpAction
	}
	for _, rel := range p.pkg.Rels(s.part) {
		if rel.External == external && rel.Type == p.r+kind && rel.Target == target {
			shape.ClickRelID, shape.ClickAction = rel.ID, action
			s.Touch()
			return nil
		}
	}
	id := p.pkg.AddRelationship(s.part, opc.Rel{Type: p.r + kind, Target: target, External: external})
	if id == "" {
		return fmt.Errorf("could not add slide relationship")
	}
	shape.ClickRelID, shape.ClickAction = id, action
	s.Touch()
	return nil
}

func (s *Slide) ShapeLink(shape *SpShape) (external string, target *Slide) {
	if s.pres == nil || shape == nil || shape.ClickRelID == "" {
		return "", nil
	}
	for _, rel := range s.pres.pkg.Rels(s.part) {
		if rel.ID != shape.ClickRelID {
			continue
		}
		if rel.External && (validPresentationURL(rel.Target) || localFileURL(rel.Target)) {
			return rel.Target, nil
		}
		if !rel.External && shape.ClickAction == slideJumpAction {
			part := opc.Resolve(s.part, rel.Target)
			for _, slide := range s.pres.Slides {
				if slide.part == part {
					return "", slide
				}
			}
		}
		break
	}
	return "", nil
}

func (p *Presentation) shapeClick(n *xmlx.Node) (*xmlx.Node, *xmlx.Node) {
	for _, tag := range []string{"nvSpPr", "nvCxnSpPr"} {
		if n := n.Child(p.p, tag); n != nil {
			return n, n.Child(p.p, "cNvPr")
		}
	}
	return nil, nil
}

func (p *Presentation) patchShapeClick(n *xmlx.Node, shape *SpShape) {
	nv, props := p.shapeClick(n)
	if props == nil {
		return
	}
	old := props.Child(p.a, "hlinkClick")
	if old.Get(p.r, "id") == shape.ClickRelID && old.Get("", "action") == shape.ClickAction {
		return
	}
	updated := *props
	if shape.ClickRelID == "" && shape.ClickAction == "" {
		dml.RemoveChild(&updated, old)
	} else {
		link := dml.Element(props, old, p.a, "a", "hlinkClick")
		link.SetAttr(p.r, "r", "id", shape.ClickRelID)
		dml.SetString(&link, "action", link.Get("", "action"), shape.ClickAction)
		if old != nil {
			dml.ReplaceChild(&updated, old, link)
		} else {
			dml.InsertBefore(&updated, link, func(n *xmlx.Node) bool { return n.Kind == xmlx.Element })
		}
	}
	nonVisual := *nv
	dml.ReplaceChild(&nonVisual, props, updated)
	dml.ReplaceChild(n, nv, nonVisual)
}

func (p *Presentation) InsertSlideNumbers(title string, onlyCurrent bool, index int) bool {
	changed := false
	for i, slide := range p.Slides {
		if (onlyCurrent && i != index) || slices.ContainsFunc(slide.Shapes, isSlideNumberShape) {
			continue
		}
		id := fmt.Sprintf("{0B6FCA42-2A2D-436A-8315-%012X}", slide.id)
		run := dml.Run{Kind: "fld", FieldType: "slidenum", FieldID: id, Text: strconv.Itoa(i + 1), SizeHundredthPt: 1400}
		slide.AddShape(&SpShape{
			Name: title, Xfrm: dml.Xfrm{OffX: p.SlideWEMU * 88 / 100, OffY: p.SlideHEMU * 88 / 100,
				ExtCX: p.SlideWEMU / 10, ExtCY: p.SlideHEMU / 10},
			Text: &dml.TextBody{Anchor: "ctr", Paras: []dml.Para{{Align: "r", Runs: []dml.Run{run}}}},
		})
		changed = true
	}
	return changed
}

func isSlideNumberShape(shape Shape) bool {
	s, ok := shape.(*SpShape)
	if !ok {
		return false
	}
	if s.Placeholder != nil && s.Placeholder.Type == "sldNum" {
		return true
	}
	if s.Text != nil {
		for _, para := range s.Text.Paras {
			for _, run := range para.Runs {
				if run.Kind == "fld" && run.FieldType == "slidenum" {
					return true
				}
			}
		}
	}
	return false
}

func (p *Presentation) refreshSlideNumbers() {
	for index, slide := range p.Slides {
		number := strconv.Itoa(index + max(1, p.root.Int("", "firstSlideNum")))
		walkShapes(slide.Shapes, func(shape Shape) {
			if s, ok := shape.(*SpShape); ok && s.Text != nil {
				for _, para := range s.Text.Paras {
					for i, run := range para.Runs {
						if run.Kind == "fld" && run.FieldType == "slidenum" && run.Text != number {
							para.Runs[i].Text = number
							slide.Touch()
						}
					}
				}
			}
		})
	}
}

// SetShapeFileLink writes a hyperlink to the selected absolute local file.
func (s *Slide) SetShapeFileLink(shape *SpShape, filename string) error {
	if !filepath.IsAbs(filename) {
		return fmt.Errorf("local hyperlink requires an absolute path")
	}
	location := filepath.ToSlash(filename)
	if !strings.HasPrefix(location, "/") {
		location = "/" + location
	}
	return s.setShapeLink(shape, (&url.URL{Scheme: "file", Path: location}).String(), true)
}

func localFileURL(raw string) bool {
	value, err := url.Parse(raw)
	return err == nil && value.Scheme == "file" && value.Host == "" && strings.HasPrefix(value.Path, "/")
}
