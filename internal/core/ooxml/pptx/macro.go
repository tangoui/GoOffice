package pptx

func (d *Presentation) MacroData() []byte        { return d.pkg.MacroData() }
func (d *Presentation) SetMacroData(data []byte) { d.pkg.SetMacroData(data) }

func (d *Presentation) HasMacroData() bool { return d.pkg.HasMacroData() }
