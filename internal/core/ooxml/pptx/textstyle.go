package pptx

import (
	"strconv"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

// TextLevelStyle returns the master's DrawingML paragraph defaults for a placeholder.
func (m *Master) TextLevelStyle(placeholder string, level int) *xmlx.Node {
	if m == nil || m.textStyles == nil || level < 0 || level > 8 {
		return nil
	}
	style := "otherStyle"
	switch placeholder {
	case "title", "ctrTitle":
		style = "titleStyle"
	case "body", "obj", "":
		style = "bodyStyle"
	}
	root := m.textStyles.Child(m.textStyles.Namespace(), style)
	tag := "lvl" + strconv.Itoa(level+1) + "pPr"
	if p := root.Child(dml.Namespace, tag); p != nil {
		return p
	}
	return root.Child(dml.StrictNamespace, tag)
}
