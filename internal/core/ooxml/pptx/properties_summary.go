package pptx

import "gooffice/internal/core/ooxml/opc"

func (p *Presentation) Properties() (opc.Properties, error) { return p.pkg.Properties() }

func (p *Presentation) SetProperties(v opc.Properties) error { return p.pkg.SetProperties(v) }
