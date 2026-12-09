package opc

import "strings"

const VBAProjectRelationship = "http://schemas.microsoft.com/office/2006/relationships/vbaProject"

func (p *Package) VBAProjectPart() *Part {
	for _, main := range p.Rels("") {
		if main.External || !strings.HasSuffix(main.Type, "/officeDocument") {
			continue
		}
		owner := Resolve("", main.Target)
		for _, rel := range p.Rels(owner) {
			if rel.Type == VBAProjectRelationship && !rel.External {
				return p.Part(Resolve(owner, rel.Target))
			}
		}
	}
	return nil
}

func (p *Package) VBAProject() []byte {
	if part := p.VBAProjectPart(); part != nil {
		return part.Data()
	}
	return nil
}
