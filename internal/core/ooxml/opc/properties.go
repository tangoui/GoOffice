package opc

import (
	"bytes"
	"context"
	"strings"

	"onepage-office/internal/core/ooxml/xmlx"
)

type Properties struct {
	Title, Author, Company, Keywords string
}

const (
	CorePropertiesPath = "docProps/core.xml"
	AppPropertiesPath  = "docProps/app.xml"
	corePropertiesNS   = "http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
	appPropertiesNS    = "http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"
	dublinCoreNS       = "http://purl.org/dc/elements/1.1/"
)

func (p *Package) Properties() (Properties, error) {
	core, app := p.propertyPart(false), p.propertyPart(true)
	return ReadProperties(partBytes(core), partBytes(app))
}

func (p *Package) SetProperties(value Properties) error {
	core, app := p.propertyPart(false), p.propertyPart(true)
	c, a, err := EncodeProperties(partBytes(core), partBytes(app), value)
	if err != nil {
		return err
	}
	if core == nil {
		p.AddPart(CorePropertiesPath, "application/vnd.openxmlformats-package.core-properties+xml", c)
		p.AddRel("", "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", CorePropertiesPath)
	} else {
		core.SetData(c)
	}
	if app == nil {
		p.AddPart(AppPropertiesPath, "application/vnd.openxmlformats-officedocument.extended-properties+xml", a)
		p.AddRel("", OfficeRel+"extended-properties", AppPropertiesPath)
	} else {
		app.SetData(a)
	}
	return nil
}

func (p *Package) propertyPart(app bool) *Part {
	suffix, fallback := "/metadata/core-properties", CorePropertiesPath
	if app {
		suffix, fallback = "/extended-properties", AppPropertiesPath
	}
	for _, rel := range p.Rels("") {
		if !rel.External && strings.HasSuffix(rel.Type, suffix) {
			return p.Part(Resolve("", rel.Target))
		}
	}
	return p.Part(fallback)
}

func partBytes(p *Part) []byte {
	if p != nil {
		return p.data
	}
	return nil
}

func ReadProperties(core, app []byte) (Properties, error) {
	c, a, err := parseProperties(core, app)
	if err != nil {
		return Properties{}, err
	}
	return Properties{
		Title:    c.Child(dublinCoreNS, "title").Content(),
		Author:   c.Child(dublinCoreNS, "creator").Content(),
		Keywords: c.Child(corePropertiesNS, "keywords").Content(),
		Company:  a.Child(a.Name.Space, "Company").Content(),
	}, nil
}

func EncodeProperties(core, app []byte, value Properties) ([]byte, []byte, error) {
	c, a, err := parseProperties(core, app)
	if err != nil {
		return nil, nil, err
	}
	setProperty(c, dublinCoreNS, "dc", "title", value.Title)
	setProperty(c, dublinCoreNS, "dc", "creator", value.Author)
	setProperty(c, corePropertiesNS, "cp", "keywords", value.Keywords)
	setProperty(a, a.Name.Space, "", "Company", value.Company)
	var cb, ab bytes.Buffer
	if err := c.EncodeContext(context.Background(), &cb); err != nil {
		return nil, nil, err
	}
	if err := a.EncodeContext(context.Background(), &ab); err != nil {
		return nil, nil, err
	}
	return cb.Bytes(), ab.Bytes(), nil
}

func parseProperties(core, app []byte) (*xmlx.Node, *xmlx.Node, error) {
	if len(core) == 0 {
		core = []byte(`<cp:coreProperties xmlns:cp="` + corePropertiesNS + `"/>`)
	}
	if len(app) == 0 {
		app = []byte(`<Properties xmlns="` + appPropertiesNS + `"/>`)
	}
	c, err := xmlx.Parse(core)
	if err != nil {
		return nil, nil, err
	}
	a, err := xmlx.Parse(app)
	return c, a, err
}

func setProperty(parent *xmlx.Node, ns, prefix, tag, value string) {
	n := parent.Child(ns, tag)
	if n != nil {
		n.SetText(value)
	} else if value != "" {
		child := xmlx.NewElement(parent, ns, prefix, tag)
		child.SetText(value)
		parent.Children = append(parent.Children, child)
	}
}
