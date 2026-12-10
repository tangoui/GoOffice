package sheet

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/xuri/excelize/v2"

	"golang.org/x/text/encoding/charmap"
	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/legacycrypto"
	"onepage-office/internal/core/officeart"
)

var (
	biffOrder      = binary.LittleEndian
	ErrInvalidBIFF = errors.New("damaged Excel binary workbook")
)

type BIFFOptions struct {
	Password             string
	ReportUnknownRecords bool
	Progress             func(BIFFProgress)
}

type BIFFProgress struct {
	Rows  int
	Bytes int64
	Total int64
}

type BIFFResult struct {
	Workbook *Workbook
	Partial  bool
}

type biffReader struct {
	ctx      context.Context
	source   *io.SectionReader
	buffer   *bufio.Reader
	position int64
	cipher   *legacycrypto.RC4
	xor      *legacycrypto.XOR
}

type biffRecord struct {
	id   uint16
	data []byte
}

func newBIFFReader(ctx context.Context, src *io.SectionReader) *biffReader {
	return &biffReader{ctx: ctx, source: src, buffer: bufio.NewReaderSize(src, 32<<10)}
}

func (r *biffReader) seek(offset int64) error {
	if offset < 0 || offset >= r.source.Size() {
		return biffError("substream offset outside workbook")
	}
	_, err := r.source.Seek(offset, io.SeekStart)
	if err != nil {
		return err
	}
	r.position = offset
	r.buffer.Reset(r.source)
	return nil
}

func (r *biffReader) next() (biffRecord, error) {
	var raw [4]byte
	if err := r.ctx.Err(); err != nil {
		return biffRecord{}, err
	}
	if _, err := io.ReadFull(r.buffer, raw[:]); err != nil {
		return biffRecord{}, biffError("missing record header")
	}
	id, n := bu16(raw[:]), int(bu16(raw[2:]))
	at := r.position + 4
	r.position = at + int64(n)
	if n > 8224 || r.position > r.source.Size() {
		return biffRecord{}, biffError("invalid record size")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r.buffer, data); err != nil {
		return biffRecord{}, biffError("truncated record")
	}
	switch id {
	case 0x809, 0x2f, 0x194, 0x195, 0xe1, 0x196, 0x138:
		return biffRecord{id, data}, nil
	}
	skip := 0
	if id == 0x85 {
		skip = min(4, n)
	}
	if r.cipher != nil {
		if err := r.cipher.Transform(data[skip:], int(at)+skip, 1024); err != nil {
			return biffRecord{}, err
		}
	} else if r.xor != nil {
		r.xor.TransformExcel(data[skip:], int(at)+n+skip)
	}
	return biffRecord{id, data}, nil
}

func (r *biffReader) continuations(first []byte) ([][]byte, error) {
	parts := [][]byte{first}
	for r.position+4 <= r.source.Size() {
		header, err := r.buffer.Peek(4)
		if err != nil {
			return nil, err
		}
		if bu16(header) != 0x3c {
			break
		}
		part, err := r.next()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part.data)
	}
	return parts, nil
}

func (r *biffReader) unlock(data []byte, password string) error {
	if len(data) < 2 {
		return biffError("truncated FILEPASS")
	}
	switch bu16(data) {
	case 0:
		if len(data) != 6 {
			return biffError("invalid XOR FILEPASS")
		}
		ansi, _ := charmap.Windows1252.NewEncoder().Bytes([]byte(password))
		xor, err := legacycrypto.NewXORExcel(password, ansi, bu16(data[2:]), bu16(data[4:]))
		if err != nil {
			return err
		}
		r.xor = &xor
	case 1:
		cipher, err := legacycrypto.NewRC4(data[2:], password)
		if err != nil {
			return err
		}
		r.cipher = cipher
	default:
		return legacycrypto.ErrEncryption
	}
	return nil
}

type biffSheet struct {
	offset  int64
	name    string
	hidden  bool
	skipped bool
}

type biffImporter struct {
	reader        *biffReader
	book          *Workbook
	options       BIFFOptions
	sheets        []biffSheet
	sst           []string
	formats       biffFormats
	names         []biffName
	externs       []biffExtern
	supbooks      []bool
	blips         []officeart.Picture
	active        int
	partial       bool
	picturesAdded bool
	rows          int
	bytes         int64
}

func ReadBIFF8(ctx context.Context, source io.ReaderAt, size int64, options BIFFOptions) (BIFFResult, error) {
	f, err := cfb.Open(source, size)
	if err != nil {
		return BIFFResult{}, err
	}
	stream, err := f.Stream("Workbook")
	if errors.Is(err, cfb.ErrStream) {
		stream, err = f.Stream("Book")
	}
	if err != nil {
		return BIFFResult{}, err
	}
	m := biffImporter{reader: newBIFFReader(ctx, stream), book: NewWorkbook(), options: options}
	if err := m.read(); err != nil {
		_ = m.book.Close()
		return BIFFResult{}, err
	}
	return BIFFResult{m.book, m.partial}, nil
}

func (m *biffImporter) read() error {
	first, err := m.reader.next()
	if err != nil {
		return err
	}
	if first.id != 0x809 || len(first.data) < 4 || bu16(first.data) != 0x0600 || bu16(first.data[2:]) != 5 {
		return biffError("expected a BIFF8 workbook globals stream")
	}
	if err := m.globals(); err != nil {
		return err
	}
	if len(m.sheets) == 0 {
		return biffError("workbook has no worksheets")
	}
	sheets := make([]*Sheet, len(m.sheets))
	count := 0
	seenRanges := make(map[int64]bool)
	for i, meta := range m.sheets {
		if meta.skipped {
			m.partial = true
			continue
		}
		if seenRanges[meta.offset] {
			return biffError("duplicate worksheet offset")
		}
		seenRanges[meta.offset] = true
		if count == 0 && m.book.sheets[0].name == meta.name {
			// The initial sheet already has the correct name.
		} else if count == 0 {
			if _, err := (RenameSheet{From: m.book.sheets[0].name, To: meta.name}).Apply(m.book); err != nil {
				return err
			}
		} else {
			if _, err := (AddSheet{Name: meta.name}).Apply(m.book); err != nil {
				return err
			}
		}
		sheets[i] = m.book.sheets[count]
		count++
	}
	if count == 0 {
		return biffError("workbook has no supported worksheets")
	}
	if m.active >= 0 && m.active < len(sheets) && sheets[m.active] != nil {
		_ = m.book.SetActiveSheet(sheets[m.active].name)
	}
	for i, meta := range m.sheets {
		s := sheets[i]
		if s == nil {
			continue
		}
		if err := m.reader.seek(meta.offset); err != nil {
			return err
		}
		if err := m.readWorksheet(s); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		if meta.hidden && s != m.book.ActiveSheet() {
			_ = m.book.file.SetSheetVisible(s.name, false)
		}
	}
	m.importNames()
	// DrawingObjects reads the serialized drawing and relationship parts.
	if m.picturesAdded {
		if err := m.book.file.Write(contextWriter{m.reader.ctx, io.Discard}); err != nil {
			return err
		}
	}
	if err := m.reader.ctx.Err(); err != nil {
		return err
	}
	m.progress(m.reader.source.Size())
	return nil
}

func (m *biffImporter) globals() error {
	m.formats.initialize()
	for {
		rec, err := m.reader.next()
		if err != nil {
			return err
		}
		m.checkRecord(rec.id)
		b := rec.data
		switch rec.id {
		case 0x0a:
			return m.formats.register(m.book)
		case 0x2f:
			if err := m.reader.unlock(b, m.options.Password); err != nil {
				return err
			}
		case 0x85:
			if len(b) < 8 || len(m.sheets) >= 4096 {
				return biffError("invalid BOUNDSHEET record")
			}
			name, ok := biffShortString(b[6:])
			if !ok || name == "" {
				return biffError("invalid worksheet name")
			}
			m.sheets = append(m.sheets, biffSheet{int64(bu32(b)), name, b[4]&3 != 0, b[5] != 0})
		case 0x3d:
			if len(b) >= 12 {
				m.active = int(bu16(b[10:]))
			}
		case 0x22:
			if len(b) >= 2 && bu16(b) == 1 {
				date1904 := true
				if err := m.book.file.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &date1904}); err != nil {
					return err
				}
			}
		case 0xfc:
			parts, err := m.reader.continuations(b)
			if err != nil {
				return err
			}
			m.sst, err = biffSST(parts)
			if err != nil {
				return err
			}
		case 0x31, 0xe0, 0x41e, 0x92:
			m.formats.record(rec)
		case 0x18:
			m.names = append(m.names, parseBIFFName(b))
		case 0x1ae:
			m.supbooks = append(m.supbooks, len(b) == 4 && bu16(b[2:]) == 0x0401)
		case 0x17:
			if len(b) >= 2 && int(bu16(b)) <= (len(b)-2)/6 {
				m.externs = nil
				for i := range int(bu16(b)) {
					at := 2 + i*6
					m.externs = append(m.externs, biffExtern{int(bu16(b[at:])), int(bu16(b[at+2:])), int(bu16(b[at+4:]))})
				}
			}
		case 0xeb:
			parts, err := m.reader.continuations(b)
			if err != nil {
				return err
			}
			m.blips = biffBlips(parts)
		}
	}
}

func (m *biffImporter) progress(position int64) {
	m.bytes = max(m.bytes, position)
	if m.options.Progress != nil {
		m.options.Progress(BIFFProgress{Rows: m.rows, Bytes: m.bytes, Total: m.reader.source.Size()})
	}
}

func biffError(detail string) error { return fmt.Errorf("%w: %s", ErrInvalidBIFF, detail) }

func bu16(b []byte) uint16 { return biffOrder.Uint16(b) }
func bu32(b []byte) uint32 { return biffOrder.Uint32(b) }

func biffErrorText(code byte) string {
	switch code {
	case 0:
		return "#NULL!"
	case 7:
		return "#DIV/0!"
	case 15:
		return "#VALUE!"
	case 23:
		return "#REF!"
	case 29:
		return "#NAME?"
	case 36:
		return "#NUM!"
	case 42:
		return "#N/A"
	default:
		return "#VALUE!"
	}
}

func biffNumber(n float64) Value {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return Value{Kind: Error, Str: "#NUM!"}
	}
	return Value{Kind: Number, Num: n}
}

func biffRK(v uint32) float64 {
	var value float64
	if v&2 == 0 {
		value = math.Float64frombits(uint64(v&^3) << 32)
	} else {
		value = float64(int32(v) >> 2)
	}
	if v&1 != 0 {
		value /= 100
	}
	return value
}

func biffSheetQuote(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func (m *biffImporter) checkRecord(id uint16) {
	if m.options.ReportUnknownRecords && !knownBIFFRecord(id) {
		m.partial = true
	}
}
