package sheet

import "onepage-office/internal/core/ooxml/opc"

func (w *Workbook) Properties() (opc.Properties, error) {
	return opc.ReadProperties(w.propertyXML(opc.CorePropertiesPath), w.propertyXML(opc.AppPropertiesPath))
}

func (w *Workbook) SetProperties(v opc.Properties) error {
	core, app, err := opc.EncodeProperties(w.propertyXML(opc.CorePropertiesPath), w.propertyXML(opc.AppPropertiesPath), v)
	if err != nil {
		return err
	}
	w.file.Pkg.Store(opc.CorePropertiesPath, core)
	w.file.Pkg.Store(opc.AppPropertiesPath, app)
	return nil
}

func (w *Workbook) propertyXML(path string) []byte {
	data, _ := w.file.Pkg.Load(path)
	xml, _ := data.([]byte)
	return xml
}
