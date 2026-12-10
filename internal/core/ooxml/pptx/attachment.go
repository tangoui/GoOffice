package pptx

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/xmlx"
)

const (
	MaxAttachmentSize = 64 << 20
	oleURI            = "http://schemas.openxmlformats.org/presentationml/2006/ole"
	nativeStream      = "\x01Ole10Native"
)

type Attachment struct {
	Name, ProgramID, IconID string
}

// AddAttachment embeds the file as an OLE Package with an icon preview.
func (s *Slide) AddAttachment(name string, data []byte, x dml.Xfrm) (*GraphicFrame, error) {
	name = attachmentName(name)
	if s.pres == nil || name == "" || len(data) > MaxAttachmentSize {
		return nil, errors.New("invalid attachment")
	}
	packageData, err := encodeAttachment(name, data)
	if err != nil {
		return nil, err
	}
	icon, err := s.pictureLink(attachmentIcon(), "png")
	if err != nil {
		return nil, err
	}
	p := s.pres
	sum := sha256.Sum256(packageData)
	part := path.Join(path.Dir(p.main), "embeddings", fmt.Sprintf("oleObject-%x.bin", sum[:12]))
	if p.pkg.Part(part) == nil {
		p.pkg.AddPart(part, "application/vnd.openxmlformats-officedocument.oleObject", packageData)
	}
	id := p.pkg.AddRel(s.part, p.r+"/oleObject", partTarget(part))
	if id == "" {
		return nil, errors.New("could not create the OLE relationship")
	}
	frame := &GraphicFrame{Name: name, URI: oleURI, RelID: id, Xfrm: x,
		Attachment: &Attachment{Name: name, ProgramID: "Package", IconID: icon}}
	s.AddShape(frame)
	return frame, nil
}

// AttachmentData reads an embedded file without following links. Ole10Native
// command and directory fields are ignored.
func (s *Slide) AttachmentData(frame *GraphicFrame) (string, []byte, error) {
	if s.pres == nil || frame == nil || frame.Attachment == nil {
		return "", nil, errors.New("attachment missing")
	}
	p := s.pres
	if asset := s.mediaAsset(frame.RelID, "", p.r+"/package"); asset.part != nil {
		name := attachmentName(frame.Attachment.Name)
		if path.Ext(name) == "" {
			name = attachmentName(asset.Name)
		}
		return name, asset.Data(), nil
	}
	asset := s.mediaAsset(frame.RelID, "", p.r+"/oleObject")
	if asset.part == nil {
		return "", nil, errors.New("embedded file missing")
	}
	return decodeAttachment(asset.Data())
}

func attachmentName(value string) string {
	name := path.Base(strings.ReplaceAll(value, "\\", "/"))
	if name == "." || name == ".." || name == "/" || len(name) > 1024 || strings.ContainsAny(name, "\x00:") {
		return ""
	}
	return name
}

func encodeAttachment(name string, data []byte) ([]byte, error) {
	var native []byte
	native = binary.LittleEndian.AppendUint16(native, 2)
	native = append(append(native, name...), 0)
	native = append(append(native, name...), 0)
	native = binary.LittleEndian.AppendUint16(native, 0)
	native = binary.LittleEndian.AppendUint16(native, 3)
	native = binary.LittleEndian.AppendUint32(native, uint32(len(name)+1))
	native = append(append(native, name...), 0)
	native = binary.LittleEndian.AppendUint32(native, uint32(len(data)))
	native = append(native, data...)
	units := utf16.Encode([]rune(name))
	for range 3 {
		native = binary.LittleEndian.AppendUint32(native, uint32(len(units)))
		for _, unit := range units {
			native = binary.LittleEndian.AppendUint16(native, unit)
		}
	}
	native = append(binary.LittleEndian.AppendUint32(nil, uint32(len(native))), native...)
	var out bytes.Buffer
	packageClass := [16]byte{0x0c, 0x00, 0x03, 0x00, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46}
	err := cfb.WriteWithClassID(&out, 512, map[string][]byte{
		nativeStream: native, "\x01Ole": {1, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	}, packageClass)
	return out.Bytes(), err
}

func decodeAttachment(packageData []byte) (string, []byte, error) {
	fail := errors.New("invalid OLE Package")
	compound, err := cfb.Open(bytes.NewReader(packageData), int64(len(packageData)))
	if err != nil {
		return "", nil, err
	}
	stream, err := compound.Stream(nativeStream)
	if err != nil || stream.Size() > MaxAttachmentSize+16384 {
		return "", nil, fail
	}
	raw, err := io.ReadAll(stream)
	if err != nil || len(raw) < 6 || binary.LittleEndian.Uint16(raw[4:]) != 2 {
		return "", nil, fail
	}
	label, rest, ok := bytes.Cut(raw[6:], []byte{0})
	if !ok {
		return "", nil, fail
	}
	_, rest, ok = bytes.Cut(rest, []byte{0})
	if !ok || len(rest) < 8 {
		return "", nil, fail
	}
	commandLen := int(binary.LittleEndian.Uint32(rest[4:]))
	rest = rest[8:]
	if commandLen > len(rest)-4 {
		return "", nil, fail
	}
	rest = rest[commandLen:]
	size := int(binary.LittleEndian.Uint32(rest))
	rest = rest[4:]
	if size > len(rest) || size > MaxAttachmentSize {
		return "", nil, fail
	}
	name := string(label)
	if !utf8.Valid(label) {
		name, _ = charmap.Windows1252.NewDecoder().String(name)
	}
	trailer := rest[size:]
	for i := 0; i < 2 && len(trailer) >= 4; i++ {
		count := int(binary.LittleEndian.Uint32(trailer))
		trailer = trailer[4:]
		if count > len(trailer)/2 {
			break
		}
		if i == 1 && count != 0 {
			wide := make([]uint16, count)
			for j := range wide {
				wide[j] = binary.LittleEndian.Uint16(trailer[j*2:])
			}
			name = strings.TrimRight(string(utf16.Decode(wide)), "\x00")
		}
		trailer = trailer[count*2:]
	}
	if name = attachmentName(name); name == "" {
		return "", nil, fail
	}
	return name, rest[:size], nil
}

func (p *Presentation) writeAttachment(graphic *xmlx.Node, frame *GraphicFrame) {
	item := frame.Attachment
	original := graphic.Child(p.p, "oleObj")
	ole := dml.Element(graphic, original, p.p, "p", "oleObj")
	ole.SetAttr(p.r, "r", "id", frame.RelID)
	if original == nil {
		ole.SetAttr("", "", "name", item.Name)
		ole.SetAttr("", "", "progId", item.ProgramID)
		ole.SetAttr("", "", "showAsIcon", "1")
		ole.SetAttr("", "", "spid", "")
		ole.SetAttr("", "", "imgW", strconv.FormatInt(frame.Xfrm.ExtCX, 10))
		ole.SetAttr("", "", "imgH", strconv.FormatInt(frame.Xfrm.ExtCY, 10))
		ole.Children = []xmlx.Node{p.node(&ole, "embed")}
		preview := &Pic{ID: frame.ID, Name: item.Name, RelID: item.IconID,
			Xfrm: dml.Xfrm{ExtCX: frame.Xfrm.ExtCX, ExtCY: frame.Xfrm.ExtCY}}
		ole.Children = append(ole.Children, p.writePic(&ole, preview))
	} else if originalPic := ole.Child(p.p, "pic"); originalPic != nil {
		pic := *originalPic
		fill := pic.Child(p.p, "blipFill")
		if oldBlip := fill.Child(p.a, "blip"); oldBlip != nil && item.IconID != oldBlip.Get(p.r, "embed") {
			blip, pictureFill := *oldBlip, *fill
			blip.SetAttr(p.r, "r", "embed", item.IconID)
			dml.ReplaceChild(&pictureFill, oldBlip, blip)
			dml.ReplaceChild(&pic, fill, pictureFill)
			dml.ReplaceChild(&ole, originalPic, pic)
		}
	}
	dml.ReplaceChild(graphic, original, ole)
}

func attachmentIcon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 80))
	draw.Draw(img, image.Rect(19, 8, 61, 72), image.NewUniform(color.NRGBA{48, 90, 169, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(23, 12, 57, 68), image.NewUniform(color.NRGBA{231, 240, 254, 255}), image.Point{}, draw.Src)
	for _, y := range []int{29, 39, 49} {
		draw.Draw(img, image.Rect(29, y, 51, y+3), image.NewUniform(color.NRGBA{48, 90, 169, 255}), image.Point{}, draw.Src)
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}
