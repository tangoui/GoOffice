// Package legacyppt imports PowerPoint 97–2003 (MS-PPT) presentations.
package legacyppt

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/legacycrypto"
	"onepage-office/internal/core/officeart"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

const (
	documentRecord   = 0x03e8
	documentAtom     = 0x03e9
	slideRecord      = 0x03ee
	slideAtom        = 0x03ef
	notesRecord      = 0x03f0
	slidePersist     = 0x03f3
	mainMaster       = 0x03f8
	slideShowInfo    = 0x03f9
	drawingGroup     = 0x040b
	drawing          = 0x040c
	placeholder      = 0x0bc3
	outlineText      = 0x0f9e
	textHeader       = 0x0f9f
	textChars        = 0x0fa0
	styleText        = 0x0fa1
	textBytes        = 0x0fa8
	slideList        = 0x0ff0
	userEdit         = 0x0ff5
	currentUser      = 0x0ff6
	persistDirectory = 0x1772
	emuPerMasterUnit = 1587.5
)

var (
	order      = binary.LittleEndian
	ErrInvalid = errors.New("damaged PowerPoint binary presentation")
)

type Result struct {
	Presentation *pptx.Presentation
	Partial      bool
}

type importer struct {
	ctx              context.Context
	stream, pictures []byte
	directory        map[uint32]uint32
	pres             *pptx.Presentation
	partial          bool
	images           []officeart.Picture
}

type slideEntry struct {
	id, persist uint32
	texts       []legacyText
}

type legacyText struct {
	kind  uint32
	value string
	style []byte
}

func Read(ctx context.Context, source io.ReaderAt, size int64) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	doc, err := cfb.Open(source, size)
	if err != nil {
		return Result{}, err
	}
	main, err := pptStream(doc, "PowerPoint Document")
	if err != nil {
		return Result{}, err
	}
	current, err := pptStream(doc, "Current User")
	if err != nil {
		return Result{}, err
	}
	user, _, err := officeart.Next(current)
	if err != nil || user.Type != currentUser || len(user.Data) < 12 {
		return Result{}, invalid("missing CurrentUserAtom")
	}
	if u32(user.Data[4:]) == 0xf3d1c4df {
		return Result{}, legacycrypto.ErrEncryption
	}
	m := importer{ctx: ctx, stream: main, directory: make(map[uint32]uint32), pres: pptx.New()}
	if doc.HasStream("Pictures") {
		m.pictures, err = pptStream(doc, "Pictures")
		if err != nil {
			return Result{}, err
		}
	}
	document, err := m.index(u32(user.Data[8:]))
	if err != nil {
		return Result{}, err
	}
	if err := m.readDocument(document); err != nil {
		return Result{}, err
	}
	return Result{m.pres, m.partial}, nil
}

func (m *importer) index(lastEdit uint32) (officeart.Record, error) {
	var docID uint32
	for offset := lastEdit; ; {
		if err := m.ctx.Err(); err != nil {
			return officeart.Record{}, err
		}
		edit, ok := recordAt(m.stream, offset)
		if !ok || edit.Type != userEdit || len(edit.Data) < 28 {
			return officeart.Record{}, invalid("invalid user edit chain")
		}
		if offset == lastEdit {
			docID = u32(edit.Data[16:])
		}
		previous, directory := u32(edit.Data[8:]), u32(edit.Data[12:])
		if directory >= offset || previous > directory {
			return officeart.Record{}, invalid("invalid persist directory offset")
		}
		index, ok := recordAt(m.stream, directory)
		if !ok || index.Type != persistDirectory {
			return officeart.Record{}, invalid("missing PersistDirectoryAtom")
		}
		for b := index.Data; len(b) != 0; {
			if len(b) < 4 {
				return officeart.Record{}, invalid("truncated persist directory")
			}
			entry := u32(b)
			count, id := int(entry>>20), entry&0xfffff
			b = b[4:]
			if count < 1 || count > len(b)/4 || id+uint32(count) > 0x100000 {
				return officeart.Record{}, invalid("invalid persist directory entry")
			}
			for i := range count {
				key := id + uint32(i)
				if _, exists := m.directory[key]; !exists {
					m.directory[key] = u32(b[i*4:])
				}
			}
			b = b[count*4:]
		}
		if previous == 0 {
			break
		}
		offset = previous
	}
	doc, ok := m.persist(docID)
	if !ok || doc.Type != documentRecord || doc.Version != 15 {
		return officeart.Record{}, invalid("missing document container")
	}
	return doc, nil
}

func (m *importer) readDocument(doc officeart.Record) error {
	var slides, masters, notes []slideEntry
	for data := doc.Data; len(data) != 0; {
		r, rest, err := officeart.Next(data)
		if err != nil {
			return invalid("truncated document container")
		}
		data = rest
		switch r.Type {
		case documentAtom:
			if len(r.Data) >= 8 {
				w, h := int32(u32(r.Data)), int32(u32(r.Data[4:]))
				if w >= 576 && w <= 32256 && h >= 576 && h <= 32256 {
					m.pres.SlideWEMU, m.pres.SlideHEMU = emu(w), emu(h)
				}
			}
		case drawingGroup:
			m.readPictures(r.Data)
		case slideList:
			items, err := readSlideList(r.Data)
			if err != nil {
				return err
			}
			switch r.Instance {
			case 0:
				slides = append(slides, items...)
			case 1:
				masters = append(masters, items...)
			case 2:
				notes = append(notes, items...)
			}
		}
	}

	layouts := make(map[uint32]*pptx.Layout)
	masterShapes := make(map[uint32][]legacyShape)
	for i, entry := range masters {
		rec, ok := m.persist(entry.persist)
		if !ok || (rec.Type != mainMaster && rec.Type != slideRecord) {
			m.partial = true
			continue
		}
		parsed := m.shapes(firstChild(rec.Data, drawing).Data, entry.texts)
		var static []pptx.Shape
		for _, shape := range parsed {
			if shape.placeholder == 0 && shape.picture == 0 && shape.x.ExtCX > 0 {
				static = append(static, shape.shape(len(static)+2))
			}
		}
		name := fmt.Sprintf("母版 %d", i+1)
		layout, err := m.pres.ImportMaster(name, dml.Paint{}, static)
		if err != nil {
			return err
		}
		masterShapes[entry.id] = parsed
		layouts[entry.id] = layout
	}

	notesByID := make(map[uint32]slideEntry)
	for _, entry := range notes {
		notesByID[entry.id] = entry
	}
	if len(slides) != 0 {
		m.pres.DeleteSlide(0)
	}
	for _, entry := range slides {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		rec, ok := m.persist(entry.persist)
		if !ok || rec.Type != slideRecord {
			return invalid("missing slide container")
		}
		meta := firstChild(rec.Data, slideAtom).Data
		layout := m.pres.Layouts[4]
		var masterID, noteID uint32
		followMaster := true
		if len(meta) >= 22 {
			masterID, noteID = u32(meta[12:]), u32(meta[16:])
			followMaster = u16(meta[20:])&1 != 0
			if match := layouts[masterID]; match != nil {
				layout = match
			}
		}
		slide := m.pres.AddSlide(layout, len(m.pres.Slides))
		slide.ShowMasterShapes = followMaster
		if info := firstChild(rec.Data, slideShowInfo).Data; len(info) >= 12 {
			slide.Hidden = u16(info[10:])&4 != 0
		}
		parsed := m.shapes(firstChild(rec.Data, drawing).Data, entry.texts)
		used := make(map[int]bool)
		for _, shape := range parsed {
			if shape.outline >= 0 {
				used[shape.outline] = true
			}
			if shape.x.ExtCX <= 0 || shape.x.ExtCY <= 0 {
				for _, inherited := range masterShapes[masterID] {
					if shape.placeholder != 0 && inheritPlaceholder(shape.placeholder, inherited.placeholder) {
						shape.x = inherited.x
						break
					}
				}
			}
			m.addShape(slide, shape)
		}
		for i, txt := range entry.texts {
			if !used[i] && strings.TrimSpace(txt.value) != "" {
				m.addShape(slide, legacyShape{text: txt, geom: "rect", x: m.fallback(i)})
			}
		}
		if note, exists := notesByID[noteID]; noteID != 0 && exists {
			slide.Notes = m.notes(note)
		}
		slide.Touch()
	}
	return m.ctx.Err()
}

func (m *importer) notes(entry slideEntry) string {
	rec, ok := m.persist(entry.persist)
	if !ok || rec.Type != notesRecord {
		m.partial = true
		return ""
	}
	var out []string
	for _, s := range m.shapes(firstChild(rec.Data, drawing).Data, entry.texts) {
		if (s.placeholder == 12 || s.text.kind == 2 || s.placeholder == 0) && strings.TrimSpace(s.text.value) != "" {
			out = append(out, strings.TrimRight(strings.ReplaceAll(s.text.value, "\r", "\n"), "\n"))
		}
	}
	return strings.Join(out, "\n")
}

func readSlideList(data []byte) ([]slideEntry, error) {
	var entries []slideEntry
	for len(data) != 0 {
		r, rest, err := officeart.Next(data)
		if err != nil {
			return nil, invalid("truncated slide list")
		}
		data = rest
		if r.Type == slidePersist {
			if len(r.Data) < 16 {
				return nil, invalid("truncated slide persist atom")
			}
			entries = append(entries, slideEntry{id: u32(r.Data[12:]), persist: u32(r.Data)})
		} else if len(entries) != 0 {
			current := &entries[len(entries)-1]
			parseTextRecord(&current.texts, r)
		}
	}
	return entries, nil
}

func parseTextRecord(texts *[]legacyText, r officeart.Record) {
	if r.Type == textHeader && len(r.Data) >= 4 {
		*texts = append(*texts, legacyText{kind: u32(r.Data)})
		return
	}
	if len(*texts) == 0 {
		return
	}
	t := &(*texts)[len(*texts)-1]
	switch r.Type {
	case textChars:
		t.value = utf16String(r.Data)
	case textBytes:
		u := make([]uint16, len(r.Data))
		for i, b := range r.Data {
			u[i] = uint16(b)
		}
		t.value = string(utf16.Decode(u))
	case styleText:
		t.style = r.Data
	}
}

func (m *importer) persist(id uint32) (officeart.Record, bool) {
	if offset, ok := m.directory[id]; ok {
		return recordAt(m.stream, offset)
	}
	return officeart.Record{}, false
}

func recordAt(data []byte, offset uint32) (officeart.Record, bool) {
	if uint64(offset) >= uint64(len(data)) {
		return officeart.Record{}, false
	}
	r, _, err := officeart.Next(data[offset:])
	return r, err == nil
}

func firstChild(data []byte, typ uint16) officeart.Record {
	for len(data) != 0 {
		r, rest, err := officeart.Next(data)
		if err != nil {
			break
		}
		if r.Type == typ {
			return r
		}
		data = rest
	}
	return officeart.Record{}
}

func pptStream(f *cfb.File, name string) ([]byte, error) {
	r, err := f.Stream(name)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func utf16String(b []byte) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, u16(b[i:]))
	}
	return string(utf16.Decode(units))
}

func u16(b []byte) uint16 { return order.Uint16(b) }
func u32(b []byte) uint32 { return order.Uint32(b) }
func emu(v int32) int64   { return int64(float64(v) * emuPerMasterUnit) }

func invalid(detail string) error { return fmt.Errorf("%w: %s", ErrInvalid, detail) }

func (m *importer) fallback(index int) dml.Xfrm {
	w, h := m.pres.SlideWEMU, m.pres.SlideHEMU
	return dml.Xfrm{OffX: w / 12, OffY: h/12 + int64(min(index, 7))*h/9, ExtCX: w * 5 / 6, ExtCY: h / 8}
}
