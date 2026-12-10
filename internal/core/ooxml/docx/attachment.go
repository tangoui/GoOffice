package docx

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"strings"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	oleNamespace = "urn:schemas-microsoft-com:office:office"
	oleNative    = "\x01Ole10Native"
)

type Attachment struct {
	Name, RelID string
	ProgID      string
	state       nodeState
}

func (*Attachment) isInline() {}

func (d *Document) Attachments() []*Attachment {
	var attachments []*Attachment
	d.walkParagraphs(func(p *Paragraph) {
		for _, item := range p.Inlines {
			if attachment, ok := item.(*Attachment); ok {
				attachments = append(attachments, attachment)
			}
		}
	})
	return attachments
}

func (d *Document) AddAttachment(name string, data []byte) (*Attachment, error) {
	name = attachmentFilename(name)
	if name == "" || uint64(len(data)) > uint64(^uint32(0))-4096 || len(name) > 255 {
		return nil, fmt.Errorf("invalid attachment name or size")
	}
	var native bytes.Buffer
	native.Write([]byte{2, 0})
	native.WriteString(name + "\x00" + name + "\x00")
	native.Write([]byte{0, 0, 3, 0})
	native.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(name)+1)))
	native.WriteString(name + "\x00")
	native.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(data))))
	native.Write(data)
	native.Write([]byte{0, 0})
	var packageData bytes.Buffer
	stream := binary.LittleEndian.AppendUint32(nil, uint32(native.Len()))
	stream = append(stream, native.Bytes()...)
	if err := cfb.Write(&packageData, 512, map[string][]byte{oleNative: stream}); err != nil {
		return nil, err
	}
	for n := 1; ; n++ {
		member := path.Join(path.Dir(d.main.name), "embeddings", fmt.Sprintf("oleObject%d.bin", n))
		if d.pkg.Part(member) != nil {
			continue
		}
		d.pkg.AddPart(member, "application/vnd.openxmlformats-officedocument.oleObject", packageData.Bytes())
		id := d.pkg.AddRel(d.main.name, d.words.rel+"/oleObject", "/"+member)
		if id == "" {
			return nil, fmt.Errorf("attachment relationship could not be created")
		}
		return &Attachment{Name: name, RelID: id, state: nodeState{part: d.main}}, nil
	}
}

func attachmentFilename(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == ".." || name == "/" || strings.ContainsRune(name, 0) {
		return ""
	}
	return name
}

func (d *Document) AttachmentData(value *Attachment) ([]byte, error) {
	name := d.main.name
	if value.state.part != nil {
		name = value.state.part.name
	}
	for _, rel := range d.pkg.Rels(name) {
		if rel.ID != value.RelID || rel.External {
			continue
		}
		if part := d.pkg.Part(opc.Resolve(name, rel.Target)); part != nil {
			switch {
			case strings.HasSuffix(rel.Type, "/package") && value.ProgID != "":
				return part.Data(), nil
			case strings.HasSuffix(rel.Type, "/oleObject"):
				_, data, err := readAttachmentPackage(part.Data())
				return data, err
			}
		}
	}
	return nil, fmt.Errorf("missing attachment package")
}

func readAttachmentPackage(data []byte) (string, []byte, error) {
	source, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", nil, err
	}
	stream, err := source.Stream(oleNative)
	if err != nil {
		return "", nil, err
	}
	raw, err := io.ReadAll(stream)
	if err != nil {
		return "", nil, err
	}
	invalid := fmt.Errorf("invalid attachment package")
	if len(raw) < 6 || raw[4] != 2 || raw[5] != 0 || uint64(binary.LittleEndian.Uint32(raw)) > uint64(len(raw)-4) {
		return "", nil, invalid
	}
	label, rest, ok := bytes.Cut(raw[6:], []byte{0})
	if !ok {
		return "", nil, invalid
	}
	_, rest, ok = bytes.Cut(rest, []byte{0})
	if !ok || len(rest) < 8 {
		return "", nil, invalid
	}
	commandSize := uint64(binary.LittleEndian.Uint32(rest[4:]))
	if commandSize+12 > uint64(len(rest)) {
		return "", nil, invalid
	}
	rest = rest[8+commandSize:]
	size := uint64(binary.LittleEndian.Uint32(rest))
	name := attachmentFilename(string(label))
	if name == "" || size > uint64(len(rest)-4) {
		return "", nil, invalid
	}
	return name, bytes.Clone(rest[4 : 4+size]), nil
}

func (d *Document) readAttachment(object *xmlx.Node, state nodeState) *Attachment {
	ole := object.Child(oleNamespace, "OLEObject")
	if ole.Get("", "ProgID") != "Package" {
		return d.readOfficeObject(object, ole, state)
	}
	id := ole.Get(d.words.rel, "id")
	for _, rel := range d.pkg.Rels(state.part.name) {
		if rel.ID == id && !rel.External && strings.HasSuffix(rel.Type, "/oleObject") {
			if part := d.pkg.Part(opc.Resolve(state.part.name, rel.Target)); part != nil {
				name, _, err := readAttachmentPackage(part.Data())
				if err == nil {
					return &Attachment{Name: name, RelID: id, state: state}
				}
			}
		}
	}
	return nil
}

func (d *Document) writeAttachment(parent *xmlx.Node, value *Attachment) xmlx.Node {
	if value.state.source != nil {
		return *value.state.source
	}
	run := d.node(parent, "r")
	object := d.node(&run, "object")
	shape := xmlx.NewElement(&object, vml, "v", "rect")
	shapeID := "_x0000_sAttachment" + value.RelID
	shape.SetAttr("", "", "id", shapeID)
	shape.SetAttr("", "", "style", "width:136pt;height:20pt")
	shape.SetAttr("", "", "strokecolor", "#718096")
	label := xmlx.NewElement(&shape, vml, "v", "textbox")
	content := d.node(&label, "txbxContent")
	paragraph := &Paragraph{Inlines: []Inline{&Run{Text: value.Name}}}
	content.Children = []xmlx.Node{d.writeParagraph(&content, paragraph)}
	label.Children = []xmlx.Node{content}
	shape.Children = []xmlx.Node{label}
	ole := xmlx.NewElement(&object, oleNamespace, "o", "OLEObject")
	ole.SetAttr("", "", "Type", "Embed")
	progID := value.ProgID
	if progID == "" {
		progID = "Package"
	}
	ole.SetAttr("", "", "ProgID", progID)
	ole.SetAttr("", "", "ShapeID", shapeID)
	ole.SetAttr("", "", "DrawAspect", "Icon")
	ole.SetAttr(d.words.rel, "r", "id", value.RelID)
	object.Children = []xmlx.Node{shape, ole}
	run.Children = []xmlx.Node{object}
	return run
}
