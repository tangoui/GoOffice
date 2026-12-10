package pptx

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

const sectionExtension = "{521415D9-36F7-43E2-AB2F-B90AF26B5E84}"

type Section struct {
	First int
	Name  string
}

type sectionBoundary struct {
	id, name string
	slideID  int
}

func (p *Presentation) sectionList() []sectionBoundary {
	if p.sectionsDirty {
		return p.sections
	}
	var out []sectionBoundary
	for _, ext := range p.root.Child(p.p, "extLst").Elements(p.p, "ext") {
		for _, section := range ext.Child(p14, "sectionLst").Elements(p14, "section") {
			slides := section.Child(p14, "sldIdLst").Elements(p14, "sldId")
			if len(slides) > 0 {
				out = append(out, sectionBoundary{id: section.Get("", "id"), name: section.Get("", "name"), slideID: slides[0].Int("", "id")})
			}
		}
	}
	return out
}

func (p *Presentation) activeSections() []sectionBoundary {
	mapping := make(map[int]sectionBoundary)
	for _, b := range p.sectionList() {
		mapping[b.slideID] = b
	}
	var result []sectionBoundary
	for _, slide := range p.Slides {
		if entry, ok := mapping[slide.id]; ok {
			result = append(result, entry)
		}
	}
	if len(result) != 0 && result[0].slideID != p.Slides[0].id {
		result = append([]sectionBoundary{{id: "{1E149019-4DF7-41B5-A750-5A8CAF619156}", name: "默认节", slideID: p.Slides[0].id}}, result...)
	}
	return result
}

func (p *Presentation) Sections() []Section {
	sections := p.activeSections()
	var out []Section
	for i, slide := range p.Slides {
		if len(sections) > 0 && sections[0].slideID == slide.id {
			out = append(out, Section{First: i, Name: sections[0].name})
			sections = sections[1:]
		}
	}
	return out
}

func (p *Presentation) SetSection(first int, name string) error {
	name = strings.TrimSpace(name)
	if first < 0 || first >= len(p.Slides) || name == "" {
		return fmt.Errorf("请输入节名称并选择起始幻灯片")
	}
	out := slices.Clone(p.activeSections())
	slideID := p.Slides[first].id
	for i := range out {
		if out[i].slideID == slideID {
			out[i].name = name
			p.sections, p.sectionsDirty = out, true
			return nil
		}
	}
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	key := fmt.Sprintf("{%X-%X-%X-%X-%X}", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
	p.sections = append(out, sectionBoundary{id: key, name: name, slideID: slideID})
	p.sectionsDirty = true
	return nil
}

func (p *Presentation) RemoveSection(first int) bool {
	if first < 0 || first >= len(p.Slides) {
		return false
	}
	id := p.Slides[first].id
	out := p.activeSections()
	after := slices.DeleteFunc(out, func(s sectionBoundary) bool { return s.slideID == id })
	if len(after) == len(out) {
		return false
	}
	p.sections, p.sectionsDirty = after, true
	return true
}

func (p *Presentation) writeSections(root *xmlx.Node) {
	original := root.Child(p.p, "extLst")
	list := dml.Element(root, original, p.p, "p", "extLst")
	var old *xmlx.Node
	for _, item := range list.Elements(p.p, "ext") {
		if item.Get("", "uri") == sectionExtension || item.Child(p14, "sectionLst") != nil {
			old = item
			break
		}
	}
	sections := p.activeSections()
	if len(sections) == 0 {
		if old != nil {
			dml.RemoveChild(&list, old)
			dml.ReplaceChild(root, original, list)
		}
		return
	}
	ext := dml.Element(&list, old, p.p, "p", "ext")
	ext.SetAttr("", "", "uri", sectionExtension)
	before := ext.Child(p14, "sectionLst")
	group := dml.Element(&ext, before, p14, "p14", "sectionLst")
	group.Children = nil
	var slideIndex int
	for i, section := range sections {
		item := xmlx.NewElement(&group, p14, "p14", "section")
		item.SetAttr("", "", "name", section.name)
		item.SetAttr("", "", "id", section.id)
		ids := xmlx.NewElement(&item, p14, "p14", "sldIdLst")
		for slideIndex < len(p.Slides) {
			id := p.Slides[slideIndex].id
			if i+1 < len(sections) && id == sections[i+1].slideID {
				break
			}
			slide := xmlx.NewElement(&ids, p14, "p14", "sldId")
			slide.SetAttr("", "", "id", strconv.Itoa(id))
			ids.Children = append(ids.Children, slide)
			slideIndex++
		}
		item.Children = append(item.Children, ids)
		group.Children = append(group.Children, item)
	}
	dml.ReplaceChild(&ext, before, group)
	dml.ReplaceChild(&list, old, ext)
	dml.ReplaceChild(root, original, list)
}

func (p *Presentation) RemoveAllSections() bool {
	if len(p.activeSections()) == 0 {
		return false
	}
	p.sections = nil
	p.sectionsDirty = true
	return true
}
