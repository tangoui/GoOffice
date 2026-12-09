package docx

import "gooffice/internal/core/ooxml/opc"

func (d *Document) Properties() (opc.Properties, error) { return d.pkg.Properties() }

func (d *Document) SetProperties(v opc.Properties) error { return d.pkg.SetProperties(v) }
