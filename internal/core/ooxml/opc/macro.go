package opc

const MacroPart = "onepage-office/macros.xml"

func (p *Package) MacroData() []byte {
	if part := p.Part(MacroPart); part != nil {
		return part.Data()
	}
	return nil
}

func (p *Package) SetMacroData(data []byte) {
	if len(data) == 0 {
		p.RemovePart(MacroPart)
		return
	}
	p.AddPart(MacroPart, "application/xml", data)
}

func (p *Package) HasMacroData() bool { return p.Part(MacroPart) != nil }
