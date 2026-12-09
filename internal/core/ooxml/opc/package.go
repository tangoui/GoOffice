// Package opc reads and writes Open Packaging Conventions archives.
package opc

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
)

const (
	contentTypes   = "[Content_Types].xml"
	typeNS         = "http://schemas.openxmlformats.org/package/2006/content-types"
	relNS          = "http://schemas.openxmlformats.org/package/2006/relationships"
	relContentType = "application/vnd.openxmlformats-package.relationships+xml"
	// OfficeRel is the base URI for Transitional Office document relationships.
	OfficeRel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
)

// Package owns the archive's members. A Package and its Parts must be used by
// one goroutine at a time. Independent packages can be used concurrently.
type Package struct {
	entries   map[string]*Part
	order     []string
	types     *metadata
	defaults  map[string]string
	overrides map[string]string
	rels      map[string]*relationships
}

// Part contains a ZIP member, using the archive name without a leading slash.
// Use SetData to replace bytes and AddPart to change the declared content type.
type Part struct {
	Name, ContentType string
	data              []byte
}

// Data returns an independent copy of the part bytes.
func (p *Part) Data() []byte { return bytes.Clone(p.data) }

// SetData replaces the part bytes with a copy.
func (p *Part) SetData(data []byte) { p.data = bytes.Clone(data) }

// Rel records one package or part relationship. Target is the original URI.
type Rel struct {
	ID, Type, Target string
	External         bool
}

type relationships struct {
	metadata *metadata
	links    []Rel
	next     int
}

// New returns an empty package. Add parts and a package-level officeDocument
// relationship before using it as an Office document.
func New() *Package {
	p := newPackage()
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="` + typeNS + `"><Default Extension="rels" ContentType="` + relContentType + `"/></Types>`)
	p.put(contentTypes, "", data)
	p.types, _ = scanXML(context.Background(), data, "Types", typeNS)
	p.defaults["rels"] = relContentType
	return p
}

func newPackage() *Package {
	return &Package{
		entries:  make(map[string]*Part),
		defaults: make(map[string]string), overrides: make(map[string]string),
		rels: make(map[string]*relationships),
	}
}

// Open reads and validates an archive without taking ownership of r.
func Open(r io.ReaderAt, size int64) (*Package, error) {
	return OpenContext(context.Background(), r, size)
}

// OpenContext is Open with cancellation while reading and validating members.
func OpenContext(ctx context.Context, r io.ReaderAt, size int64) (*Package, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("open ZIP: %w", err)
	}
	p := newPackage()
	for _, file := range z.File {
		name := file.Name
		if !validName(strings.TrimSuffix(name, "/")) {
			return nil, fmt.Errorf("invalid ZIP member name %q", name)
		}
		if p.entries[name] != nil {
			return nil, fmt.Errorf("duplicate ZIP member %q", name)
		}
		data, err := readMember(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		p.put(name, "", data)
	}
	if err := p.readMetadata(ctx); err != nil {
		return nil, err
	}
	return p, nil
}

func readMember(ctx context.Context, file *zip.File) ([]byte, error) {
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(contextReader{ctx, r})
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(data)
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.HasPrefix(name, "../") &&
		!strings.HasPrefix(name, "/") && !strings.ContainsAny(name, "\\\x00") && path.Clean(name) == name
}

func (p *Package) put(name, kind string, data []byte) *Part {
	part := p.entries[name]
	if part == nil {
		part = &Part{Name: name}
		p.entries[name] = part
		p.order = append(p.order, name)
	}
	part.ContentType, part.data = kind, data
	return part
}

func (p *Package) readMetadata(ctx context.Context) error {
	types := p.entries[contentTypes]
	if types == nil {
		return fmt.Errorf("%s: missing member", contentTypes)
	}
	var err error
	p.types, err = scanXML(ctx, types.data, "Types", typeNS)
	if err != nil {
		return fmt.Errorf("%s: %w", contentTypes, err)
	}
	for _, child := range p.types.children {
		switch child.name {
		case "Default":
			p.defaults[strings.ToLower(child.attr("Extension"))] = child.attr("ContentType")
		case "Override":
			p.overrides[strings.TrimPrefix(child.attr("PartName"), "/")] = child.attr("ContentType")
		}
	}
	for _, name := range p.order {
		if name == contentTypes || strings.HasSuffix(name, "/") {
			continue
		}
		part := p.entries[name]
		part.ContentType = p.overrides[name]
		if part.ContentType == "" {
			part.ContentType = p.defaults[strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))]
		}
		if part.ContentType == "" {
			return fmt.Errorf("%s: content type missing in %s", name, contentTypes)
		}
		if source, ok := relSource(name); ok {
			if err := p.readRels(ctx, source, part); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		} else if isXML(part) {
			if _, err := scanXML(ctx, part.data, "", ""); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func isXML(part *Part) bool {
	kind, _, _ := strings.Cut(part.ContentType, ";")
	return strings.HasSuffix(kind, "+xml") || kind == "application/xml" ||
		kind == "text/xml" || strings.EqualFold(path.Ext(part.Name), ".xml")
}

func (p *Package) readRels(ctx context.Context, source string, part *Part) error {
	if source != "" && p.Part(source) == nil {
		return fmt.Errorf("missing relationship source %q", source)
	}
	meta, err := scanXML(ctx, part.data, "Relationships", relNS)
	if err != nil {
		return err
	}
	set := &relationships{metadata: meta, next: 1}
	seen := make(map[string]bool)
	for _, child := range meta.children {
		if child.name != "Relationship" {
			continue
		}
		rel := Rel{ID: child.attr("Id"), Type: child.attr("Type"), Target: child.attr("Target"),
			External: child.attr("TargetMode") == "External"}
		if rel.ID == "" || rel.Type == "" || rel.Target == "" || seen[rel.ID] {
			return fmt.Errorf("incomplete or duplicate relationship %q", rel.ID)
		}
		if !rel.External {
			target := Resolve(source, rel.Target)
			if target == "" || p.Part(target) == nil {
				return fmt.Errorf("relationship %s targets missing part %q", rel.ID, rel.Target)
			}
		}
		seen[rel.ID] = true
		set.links = append(set.links, rel)
	}
	p.rels[source] = set
	return nil
}

func relSource(name string) (string, bool) {
	if name == "_rels/.rels" {
		return "", true
	}
	dir, base := path.Split(name)
	parent, last := path.Split(strings.TrimSuffix(dir, "/"))
	if last != "_rels" || !strings.HasSuffix(base, ".rels") {
		return "", false
	}
	return parent + strings.TrimSuffix(base, ".rels"), true
}

func relName(source string) string {
	dir, base := path.Split(source)
	return dir + "_rels/" + base + ".rels"
}

// Resolve resolves an internal target against a source name and drops any
// fragment. It returns an empty string for an invalid target.
func Resolve(source, target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.ForceQuery {
		return ""
	}
	if u.Path == "" {
		return strings.TrimPrefix(source, "/")
	}
	name := strings.TrimPrefix(u.Path, "/")
	if !strings.HasPrefix(u.Path, "/") {
		name = path.Join(path.Dir(strings.TrimPrefix(source, "/")), name)
	} else {
		name = path.Clean(name)
	}
	if !validName(name) {
		return ""
	}
	return name
}

// Part returns a named ordinary part, or nil. A leading slash is accepted.
func (p *Package) Part(name string) *Part {
	name = strings.TrimPrefix(name, "/")
	if _, isRel := relSource(name); isRel || name == contentTypes || strings.HasSuffix(name, "/") {
		return nil
	}
	return p.entries[name]
}

// Parts returns ordinary parts in ZIP member order.
func (p *Package) Parts() []*Part {
	parts := make([]*Part, 0, len(p.entries))
	for _, name := range p.order {
		if part := p.Part(name); part != nil {
			parts = append(parts, part)
		}
	}
	return parts
}

// Rels returns a copy of the relationships. An empty source means package-level.
func (p *Package) Rels(source string) []Rel {
	if set := p.rels[strings.TrimPrefix(source, "/")]; set != nil {
		return slices.Clone(set.links)
	}
	return nil
}

// AddPart adds or replaces an ordinary part. It returns nil for an invalid
// name or empty content type.
func (p *Package) AddPart(name, contentType string, data []byte) *Part {
	name = strings.TrimPrefix(name, "/")
	if _, isRel := relSource(name); isRel || !validName(name) || name == contentTypes || contentType == "" {
		return nil
	}
	p.setContentType(name, contentType)
	return p.put(name, contentType, bytes.Clone(data))
}

func (p *Package) setContentType(name, contentType string) {
	if existing, ok := p.overrides[name]; ok {
		if existing == contentType {
			return
		}
		p.types.remove("Override", "PartName", "/"+name)
		delete(p.overrides, name)
	}
	if contentType != "" && p.defaults[strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))] != contentType {
		p.overrides[name] = contentType
		p.types.add("Override", "PartName", "/"+name, "ContentType", contentType)
	}
}

// AddRel adds an internal relationship and returns its ID, or an empty string
// if the source or target is missing.
func (p *Package) AddRel(source, typ, target string) string {
	return p.AddRelationship(source, Rel{Type: typ, Target: target})
}

// AddRelationship adds a relationship, optionally with a specific ID.
// It returns an empty string for invalid inputs or an ID already in use.
func (p *Package) AddRelationship(source string, rel Rel) string {
	source = strings.TrimPrefix(source, "/")
	if (source != "" && p.Part(source) == nil) || rel.Type == "" || rel.Target == "" ||
		(!rel.External && p.Part(Resolve(source, rel.Target)) == nil) {
		return ""
	}
	set := p.rels[source]
	if set == nil {
		name := relName(source)
		data := []byte(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="` + relNS + `"></Relationships>`)
		p.put(name, relContentType, data)
		set = &relationships{next: 1}
		set.metadata, _ = scanXML(context.Background(), data, "Relationships", relNS)
		p.rels[source] = set
	}
	inUse := func(id string) bool {
		return slices.ContainsFunc(set.links, func(r Rel) bool { return r.ID == id })
	}
	if rel.ID == "" {
		for {
			rel.ID = fmt.Sprintf("rId%d", set.next)
			set.next++
			if !inUse(rel.ID) {
				break
			}
		}
	} else if inUse(rel.ID) {
		return ""
	}
	attrs := []string{"Id", rel.ID, "Type", rel.Type, "Target", rel.Target}
	if rel.External {
		attrs = append(attrs, "TargetMode", "External")
	}
	set.metadata.add("Relationship", attrs...)
	set.links = append(set.links, rel)
	return rel.ID
}

// RemoveRelationship removes a relationship by ID without removing its target.
func (p *Package) RemoveRelationship(source, id string) {
	if set := p.rels[strings.TrimPrefix(source, "/")]; set != nil {
		set.metadata.remove("Relationship", "Id", id)
		set.links = slices.DeleteFunc(set.links, func(r Rel) bool { return r.ID == id })
	}
}

// RemovePart also removes its content type override and all relationships
// to and from it. Other parts remain available.
func (p *Package) RemovePart(name string) {
	name = strings.TrimPrefix(name, "/")
	if p.Part(name) == nil {
		return
	}
	p.setContentType(name, "")
	delete(p.entries, name)
	delete(p.entries, relName(name))
	delete(p.rels, name)
	p.order = slices.DeleteFunc(p.order, func(n string) bool { return n == name || n == relName(name) })
	for source, set := range p.rels {
		set.links = slices.DeleteFunc(set.links, func(r Rel) bool {
			remove := !r.External && Resolve(source, r.Target) == name
			if remove {
				set.metadata.remove("Relationship", "Id", r.ID)
			}
			return remove
		})
	}
}
