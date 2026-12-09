package docx

func (d *Document) MacroData() []byte        { return d.pkg.MacroData() }
func (d *Document) SetMacroData(data []byte) { d.pkg.SetMacroData(data) }

func (d *Document) HasMacroData() bool { return d.pkg.HasMacroData() }
