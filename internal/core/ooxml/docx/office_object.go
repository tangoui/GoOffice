package docx

import (
	"bytes"
	"fmt"
	"path"
	"strings"

	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

type officeObject struct {
	extension, main, format, progID string
}

var officeObjects = []officeObject{
	{".docx", "word/document.xml", "wordprocessingml.document", "Word.Document.12"},
	{".xlsx", "xl/workbook.xml", "spreadsheetml.sheet", "Excel.Sheet.12"},
	{".pptx", "ppt/presentation.xml", "presentationml.presentation", "PowerPoint.Show.12"},
}

func (d *Document) AddOfficeObject(name string, data []byte) (*Attachment, error) {
	name = attachmentFilename(name)
	if name == "" {
		return nil, fmt.Errorf("invalid object name")
	}
	for _, spec := range officeObjects {
		if !strings.EqualFold(path.Ext(name), spec.extension) {
			continue
		}
		embedded, err := opc.Open(bytes.NewReader(data), int64(len(data)))
		if err != nil || embedded.Part(spec.main) == nil {
			return nil, fmt.Errorf("invalid %s object", spec.extension)
		}
		for n := 1; ; n++ {
			member := path.Join(path.Dir(d.main.name), "embeddings", fmt.Sprintf("officeObject%d%s", n, spec.extension))
			if d.pkg.Part(member) != nil {
				continue
			}
			d.pkg.AddPart(member, "application/vnd.openxmlformats-officedocument."+spec.format, data)
			id := d.pkg.AddRel(d.main.name, d.words.rel+"/package", "/"+member)
			if id == "" {
				return nil, fmt.Errorf("object relationship could not be created")
			}
			return &Attachment{Name: name, RelID: id, ProgID: spec.progID, state: nodeState{part: d.main}}, nil
		}
	}
	return nil, fmt.Errorf("unsupported office object format")
}

func (d *Document) readOfficeObject(object, ole *xmlx.Node, state nodeState) *Attachment {
	id, progID := ole.Get(d.words.rel, "id"), ole.Get("", "ProgID")
	for _, spec := range officeObjects {
		if spec.progID != progID {
			continue
		}
		for _, rel := range d.pkg.Rels(state.part.name) {
			if rel.ID != id || rel.External || !strings.HasSuffix(rel.Type, "/package") {
				continue
			}
			member := opc.Resolve(state.part.name, rel.Target)
			if part := d.pkg.Part(member); part != nil {
				name := attachmentFilename(descendant(object, d.words.word, "t").Content())
				if name == "" || !strings.EqualFold(path.Ext(name), spec.extension) {
					name = path.Base(member)
				}
				return &Attachment{Name: name, RelID: id, ProgID: progID, state: state}
			}
		}
	}
	return nil
}
