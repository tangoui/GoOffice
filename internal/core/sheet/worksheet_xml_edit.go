package sheet

import (
	"bytes"
	"fmt"

	"onepage-office/internal/core/ooxml/xmlx"
)

func (w *Workbook) editWorksheetXML(ws *Sheet, region Range, edit func(*xmlx.Node) error) (Op, error) {
	return w.reshape(Change{Sheet: ws.name, Rng: region}, [2]string{}, func() error {
		if _, err := w.file.WriteToBuffer(); err != nil {
			return err
		}
		part, found := w.file.Pkg.Load(ws.part)
		if !found {
			return fmt.Errorf("missing worksheet part %q", ws.part)
		}
		root, err := xmlx.Parse(part.([]byte))
		if err != nil {
			return err
		}
		if err := edit(root); err != nil {
			return err
		}
		var data bytes.Buffer
		if err := root.Encode(&data); err != nil {
			return err
		}
		w.file.Pkg.Store(ws.part, data.Bytes())
		w.file.Sheet.Delete(ws.part)
		return nil
	})
}
