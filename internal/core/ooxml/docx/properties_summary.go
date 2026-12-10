package docx

import "onepage-office/internal/core/ooxml/opc"

func (d *Document) Properties() (opc.Properties, error) { return d.pkg.Properties() }

func (d *Document) SetProperties(v opc.Properties) error { return d.pkg.SetProperties(v) }
