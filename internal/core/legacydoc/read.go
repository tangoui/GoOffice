// Package legacydoc imports Word 97–2003 (MS-DOC) into the Word document model.
package legacydoc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/legacycrypto"
	"onepage-office/internal/core/ooxml/docx"
)

var (
	order      = binary.LittleEndian
	ErrInvalid = errors.New("damaged Word binary document")
)

type Options struct {
	Password string
	Progress func(int)
}

type Result struct {
	Document *docx.Document
	Partial  bool
}

type importer struct {
	doc         *docx.Document
	main, table []byte
	data        []byte
	pairs       []byte
	pieces      []piece
	text        []uint16
	chap, pap   []formatRun
	fonts       []string
	notes       map[int]docx.FootnoteRef
	partial     bool
	lengths     [7]int
	context     context.Context
	progress    func(int)
}

type piece struct {
	first, last int
	offset      int
	stride      int
}

func Read(ctx context.Context, source io.ReaderAt, size int64, options Options) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	f, err := cfb.Open(source, size)
	if err != nil {
		return Result{}, err
	}
	main, err := readStream(f, "WordDocument")
	if err != nil {
		return Result{}, err
	}
	if len(main) < 68 || u16(main) != 0xa5ec || u16(main[2:]) < 0xc1 {
		return Result{}, invalid("expected a Word 97 or later FIB")
	}
	flags := u16(main[10:])
	tableName := "0Table"
	if flags&0x0200 != 0 {
		tableName = "1Table"
	}
	table, err := readStream(f, tableName)
	if err != nil {
		return Result{}, err
	}
	var data []byte
	if f.HasStream("Data") {
		data, err = readStream(f, "Data")
		if err != nil {
			return Result{}, err
		}
	}
	if flags&0x0100 != 0 {
		if err := decrypt(main, table, data, flags, options.Password); err != nil {
			return Result{}, err
		}
	}
	m := importer{doc: docx.New(), main: main, table: table, data: data, context: ctx, progress: options.Progress,
		notes: make(map[int]docx.FootnoteRef)}
	if err := m.readFIB(); err != nil {
		return Result{}, err
	}
	m.report(10)
	if err := m.readPieces(); err != nil {
		return Result{}, err
	}
	m.fonts = readFonts(m.tablePart(15))
	m.readStyles()
	m.chap = m.formatRuns(12, false)
	m.pap = m.formatRuns(13, true)
	m.report(25)
	m.readNotes(2, 3, m.lengths[0], m.lengths[1], false)
	m.readNotes(46, 47, m.lengths[0]+m.lengths[1]+m.lengths[2]+m.lengths[3], m.lengths[4], true)
	if err := m.readBody(); err != nil {
		return Result{}, err
	}
	m.readHeaders()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	m.report(100)
	return Result{m.doc, m.partial}, nil
}

func readStream(f *cfb.File, name string) ([]byte, error) {
	s, err := f.Stream(name)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(s)
}

func decrypt(main, table, data []byte, flags uint16, password string) error {
	key := u32(main[14:])
	if flags&0x8000 != 0 {
		ansi, _ := codePage(u16(main[6:])).NewEncoder().Bytes([]byte(password))
		xor, err := legacycrypto.NewXORWord(password, ansi, key)
		if err != nil {
			return err
		}
		xor.TransformWord(main[68:], 68)
		xor.TransformWord(table, 0)
		xor.TransformWord(data, 0)
		return nil
	}
	if uint64(key) > uint64(len(table)) {
		return invalid("encryption header outside table stream")
	}
	cipher, err := legacycrypto.NewRC4(table[:key], password)
	if err != nil {
		return err
	}
	for _, stream := range []struct {
		bytes []byte
		start int
	}{{main, 68}, {table, int(key)}, {data, 0}} {
		if err := cipher.Transform(stream.bytes[stream.start:], stream.start, 512); err != nil {
			return err
		}
	}
	return nil
}

func (m *importer) report(p int) {
	if m.progress != nil {
		m.progress(p)
	}
}

func (m *importer) readFIB() error {
	pos := 32 + 2 + 2*int(u16(m.main[32:]))
	if pos+2 > len(m.main) {
		return invalid("truncated FibRgW")
	}
	n := int(u16(m.main[pos:]))
	pos += 2
	if n < 11 || pos+n*4+2 > len(m.main) {
		return invalid("truncated FibRgLw97")
	}
	lengths := [...]int{3, 4, 5, 7, 8, 9, 10}
	for i, index := range lengths {
		m.lengths[i] = int(u32(m.main[pos+index*4:]))
	}
	pos += n * 4
	count := int(u16(m.main[pos:]))
	pos += 2
	if count <= 33 || pos+count*8 > len(m.main) {
		return invalid("missing FibRgFcLcb97")
	}
	m.pairs = m.main[pos : pos+count*8]
	return nil
}

func (m *importer) tablePart(index int) []byte {
	if index >= len(m.pairs)/8 {
		return nil
	}
	fc, size := u32(m.pairs[index*8:]), u32(m.pairs[index*8+4:])
	if size == 0 {
		return nil
	}
	b := span(m.table, uint64(fc), uint64(size))
	if b == nil {
		m.partial = true
	}
	return b
}

func (m *importer) readPieces() error {
	clx := m.tablePart(33)
	for len(clx) >= 3 && clx[0] == 1 {
		n := int(u16(clx[1:])) + 3
		if n > len(clx) {
			return invalid("truncated CLX property list")
		}
		clx = clx[n:]
	}
	if len(clx) < 9 || clx[0] != 2 {
		return invalid("missing piece table")
	}
	n := uint64(u32(clx[1:]))
	plc := span(clx, 5, n)
	if len(plc) < 4 || (len(plc)-4)%12 != 0 {
		return invalid("malformed piece table")
	}
	count := (len(plc) - 4) / 12
	cps := plc[:4*(count+1)]
	last := uint64(u32(cps[count*4:]))
	if last > uint64(len(m.main))*2 {
		return invalid("impossible piece table character count")
	}
	var required uint64
	for _, length := range m.lengths {
		required += uint64(length)
	}
	if required > last || u32(cps) != 0 {
		return invalid("piece table does not cover the document")
	}
	m.text = make([]uint16, 0, int(last))
	for i := range count {
		if err := m.context.Err(); err != nil {
			return err
		}
		first, end := int(u32(cps[i*4:])), int(u32(cps[(i+1)*4:]))
		fc := u32(plc[len(cps)+i*8+2:])
		offset, stride := int(fc&0x3fffffff), 2
		if fc&0x40000000 != 0 {
			offset, stride = offset/2, 1
		}
		if end < first || uint64(end) > last {
			return invalid("invalid piece character range")
		}
		raw := span(m.main, uint64(offset), uint64(end-first)*uint64(stride))
		if raw == nil {
			return invalid("piece outside WordDocument")
		}
		m.pieces = append(m.pieces, piece{first, end, offset, stride})
		if stride == 2 {
			for j := 0; j < len(raw); j += 2 {
				m.text = append(m.text, u16(raw[j:]))
			}
		} else {
			for _, ch := range raw {
				m.text = append(m.text, uint16(charmap.Windows1252.DecodeByte(ch)))
			}
		}
	}
	return nil
}

func (m *importer) offset(cp int) int {
	i := sort.Search(len(m.pieces), func(i int) bool { return m.pieces[i].last > cp })
	if i == len(m.pieces) {
		return -1
	}
	p := m.pieces[i]
	return p.offset + (cp-p.first)*p.stride
}

func codePage(lcid uint16) encoding.Encoding {
	switch lcid {
	case 0x0404, 0x0c04, 0x1404:
		return traditionalchinese.Big5
	case 0x0804, 0x1004:
		return simplifiedchinese.GBK
	case 0x0411:
		return japanese.ShiftJIS
	case 0x0412:
		return korean.EUCKR
	case 0x0419, 0x0422, 0x0423:
		return charmap.Windows1251
	case 0x0408:
		return charmap.Windows1253
	case 0x041f:
		return charmap.Windows1254
	case 0x040d:
		return charmap.Windows1255
	case 0x0401:
		return charmap.Windows1256
	default:
		return charmap.Windows1252
	}
}

func wide(raw []byte) string {
	var units []uint16
	for i := 0; i+1 < len(raw); i += 2 {
		units = append(units, u16(raw[i:]))
	}
	return string(utf16.Decode(units))
}

func span(data []byte, offset, size uint64) []byte {
	if offset > uint64(len(data)) || size > uint64(len(data))-offset {
		return nil
	}
	return data[offset : offset+size]
}

func u16(b []byte) uint16 { return order.Uint16(b) }
func u32(b []byte) uint32 { return order.Uint32(b) }
func i16(b []byte) int    { return int(int16(u16(b))) }

func invalid(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalid, message)
}

// plc returns the position array and the parallel fixed-size entries.
func plc(data []byte, unit int) ([]byte, []byte, int) {
	if len(data) < 4 || (len(data)-4)%(unit+4) != 0 {
		return nil, nil, 0
	}
	n := (len(data) - 4) / (unit + 4)
	return data[:(n+1)*4], data[(n+1)*4:], n
}

func trimGuard(text []uint16, first, last int) int {
	if first < last && text[last-1] == '\r' {
		return last - 1
	}
	return last
}

func trimWideNUL(raw []byte) []byte {
	for i := 0; i+1 < len(raw); i += 2 {
		if bytes.Equal(raw[i:i+2], []byte{0, 0}) {
			return raw[:i]
		}
	}
	return raw
}
