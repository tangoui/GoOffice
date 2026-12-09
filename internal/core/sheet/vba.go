package sheet

import "bytes"

const vbaProjectPart = "xl/vbaProject.bin"

func (w *Workbook) HasVBAProject() bool {
	_, ok := w.file.Pkg.Load(vbaProjectPart)
	return ok
}

func (w *Workbook) VBAProject() []byte {
	if value, ok := w.file.Pkg.Load(vbaProjectPart); ok {
		return bytes.Clone(value.([]byte))
	}
	return nil
}
