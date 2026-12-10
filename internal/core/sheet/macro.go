package sheet

import (
	"bytes"

	"onepage-office/internal/core/ooxml/opc"
)

func (w *Workbook) MacroData() []byte {
	if value, ok := w.file.Pkg.Load(opc.MacroPart); ok {
		return bytes.Clone(value.([]byte))
	}
	return nil
}

type SetMacroData struct{ Data []byte }

func (op SetMacroData) Apply(w *Workbook) (Op, error) {
	previous := w.MacroData()
	if bytes.Equal(previous, op.Data) {
		return nil, nil
	}
	if len(op.Data) == 0 {
		w.file.Pkg.Delete(opc.MacroPart)
	} else {
		w.file.Pkg.Store(opc.MacroPart, bytes.Clone(op.Data))
	}
	return SetMacroData{previous}, nil
}

func (w *Workbook) HasMacroData() bool {
	_, ok := w.file.Pkg.Load(opc.MacroPart)
	return ok
}
