package docx

func (d *Document) HasVBAProject() bool { return d.pkg.VBAProjectPart() != nil }
func (d *Document) VBAProject() []byte  { return d.pkg.VBAProject() }
