package macro

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"onepage-office/internal/core/cfb"
)

const maxVBABytes = 16 << 20

var ovbaOrder = binary.LittleEndian
var errOVBA = errors.New("invalid MS-OVBA compressed container")

// DecompressOVBA decodes the MS-OVBA compressed container, including
// overlapping copy tokens and uncompressed 4 KiB chunks.
func DecompressOVBA(in []byte) ([]byte, error) {
	if len(in) == 0 || in[0] != 1 {
		return nil, errOVBA
	}
	in = in[1:]
	var out []byte
	for len(in) > 0 {
		if len(in) < 2 {
			return nil, errOVBA
		}
		header := ovbaOrder.Uint16(in)
		size := int(header&0xfff) + 3
		if header&0x7000 != 0x3000 || size > len(in) || len(out) > maxVBABytes-4096 {
			return nil, errOVBA
		}
		chunk := in[2:size]
		in = in[size:]
		if header&0x8000 == 0 {
			if len(chunk) != 4096 {
				return nil, errOVBA
			}
			out = append(out, chunk...)
			continue
		}
		start := len(out)
		for len(chunk) > 0 {
			flags := chunk[0]
			chunk = chunk[1:]
			if len(chunk) == 0 {
				return nil, errOVBA
			}
			for bit := 0; bit < 8 && len(chunk) > 0; bit++ {
				written := len(out) - start
				if written >= 4096 {
					return nil, errOVBA
				}
				if flags&(1<<bit) == 0 {
					out = append(out, chunk[0])
					chunk = chunk[1:]
					continue
				}
				if len(chunk) < 2 || written == 0 {
					return nil, errOVBA
				}
				token := int(ovbaOrder.Uint16(chunk))
				chunk = chunk[2:]
				offsetBits := max(4, bits.Len(uint(written-1)))
				lengthMask := (1 << (16 - offsetBits)) - 1
				count, distance := (token&lengthMask)+3, (token>>(16-offsetBits))+1
				if distance > written || count > 4096-written {
					return nil, errOVBA
				}
				for range count {
					out = append(out, out[len(out)-distance])
				}
			}
		}
	}
	return out, nil
}

type VBAModule struct {
	Name, Source string
}

type vbaModuleRecord struct {
	name, stream string
	offset       uint32
	hasOffset    bool
}

// ReadVBAProject reads source text from the dir and module streams. Compiled
// performance caches, attributes and project metadata are never executed.
func ReadVBAProject(project []byte) ([]VBAModule, error) {
	if len(project) == 0 {
		return nil, nil
	}
	if len(project) > maxVBABytes {
		return nil, errors.New("VBA project is too large")
	}
	file, err := cfb.Open(bytes.NewReader(project), int64(len(project)))
	if err != nil {
		return nil, err
	}
	dir, err := file.Stream("VBA/dir")
	if err != nil {
		return nil, err
	}
	compressed, err := io.ReadAll(dir)
	if err != nil {
		return nil, err
	}
	data, err := DecompressOVBA(compressed)
	if err != nil {
		return nil, err
	}
	codePage, records, err := readVBADir(data)
	if err != nil {
		return nil, err
	}
	modules := make([]VBAModule, 0, len(records))
	total := 0
	for _, record := range records {
		stream, err := file.Stream("VBA/" + record.stream)
		if err != nil {
			return nil, err
		}
		if int64(record.offset) >= stream.Size() {
			return nil, errors.New("VBA module source offset is outside its stream")
		}
		if _, err = stream.Seek(int64(record.offset), io.SeekStart); err != nil {
			return nil, err
		}
		compressed, err = io.ReadAll(stream)
		if err != nil {
			return nil, err
		}
		expanded, err := DecompressOVBA(compressed)
		if err != nil {
			return nil, err
		}
		total += len(expanded)
		if len(expanded) > MaxSourceBytes || total > maxVBABytes {
			return nil, errors.New("VBA source is too large")
		}
		source, err := decodeVBAText(expanded, codePage)
		if err != nil {
			return nil, err
		}
		modules = append(modules, VBAModule{Name: record.name, Source: source})
	}
	return modules, nil
}

func readVBARecord(data []byte) (id uint16, value, rest []byte, ok bool) {
	if len(data) < 6 {
		return 0, nil, nil, false
	}
	size := int64(ovbaOrder.Uint32(data[2:]))
	if size > int64(len(data)-6) {
		return 0, nil, nil, false
	}
	return ovbaOrder.Uint16(data), data[6 : 6+size], data[6+size:], true
}

func readVBADir(data []byte) (uint16, []vbaModuleRecord, error) {
	var codePage uint16
	for len(data) > 0 && codePage == 0 {
		id, value, rest, ok := readVBARecord(data)
		if !ok {
			break
		}
		switch id {
		case 1, 2, 0x14, 0x4a:
		case 3:
			if len(value) == 2 {
				codePage = ovbaOrder.Uint16(value)
			}
		default:
			return 0, nil, errors.New("VBA project code page is missing")
		}
		data = rest
	}
	if codePage == 0 {
		return 0, nil, errors.New("VBA project code page is missing")
	}
	// The reference records preceding PROJECTMODULES contain type-specific
	// layouts. Match the modules record and its following cookie, then validate
	// all declared module records and the final project terminator.
	marker := []byte{0x0f, 0, 2, 0, 0, 0}
	for position := 0; position < len(data); {
		index := bytes.Index(data[position:], marker)
		if index < 0 {
			break
		}
		start := position + index
		_, count, rest, ok := readVBARecord(data[start:])
		if ok {
			id, cookie, body, ok := readVBARecord(rest)
			if ok && id == 0x13 && len(cookie) == 2 {
				records, ok := readVBAModules(body, int(ovbaOrder.Uint16(count)), codePage)
				if ok {
					return codePage, records, nil
				}
			}
		}
		position = start + len(marker)
	}
	return 0, nil, errors.New("VBA project module directory is invalid")
}

func readVBAModules(data []byte, count int, codePage uint16) ([]vbaModuleRecord, bool) {
	if count > 1024 {
		return nil, false
	}
	modules := make([]vbaModuleRecord, 0, count)
	for range count {
		if len(data) < 6 || ovbaOrder.Uint16(data) != 0x19 {
			return nil, false
		}
		var m vbaModuleRecord
		for {
			id, value, rest, ok := readVBARecord(data)
			if !ok {
				return nil, false
			}
			data = rest
			var err error
			switch id {
			case 0x19:
				m.name, err = decodeVBAText(value, codePage)
			case 0x1a:
				m.stream, err = decodeVBAText(value, codePage)
			case 0x47:
				if len(value) > 0 {
					m.name, err = decodeVBAUnicode(value)
				}
			case 0x32:
				if len(value) > 0 {
					m.stream, err = decodeVBAUnicode(value)
				}
			case 0x31:
				if len(value) != 4 {
					return nil, false
				}
				m.offset, m.hasOffset = ovbaOrder.Uint32(value), true
			case 0x1c, 0x48, 0x1e, 0x2c, 0x21, 0x22, 0x25, 0x28, 0x2b:
			default:
				return nil, false
			}
			if err != nil {
				return nil, false
			}
			if id == 0x2b {
				if len(value) != 0 || !m.hasOffset || m.name == "" || m.stream == "" || strings.ContainsAny(m.stream, "/\\\x00") {
					return nil, false
				}
				modules = append(modules, m)
				break
			}
		}
	}
	id, value, tail, ok := readVBARecord(data)
	return modules, ok && id == 0x10 && len(value) == 0 && len(tail) == 0
}

func decodeVBAUnicode(data []byte) (string, error) {
	if len(data)%2 != 0 {
		return "", errors.New("invalid VBA Unicode string")
	}
	runes := make([]uint16, len(data)/2)
	for i := range runes {
		runes[i] = ovbaOrder.Uint16(data[i*2:])
	}
	return string(utf16.Decode(runes)), nil
}

func decodeVBAText(data []byte, cp uint16) (string, error) {
	if cp == 65001 && utf8.Valid(data) {
		return string(data), nil
	}
	ascii := true
	for _, b := range data {
		if b >= 128 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(data), nil
	}
	names := map[uint16]string{874: "windows-874", 932: "shift_jis", 936: "gbk", 949: "euc-kr", 950: "big5", 10000: "macintosh"}
	name := names[cp]
	if cp >= 1250 && cp <= 1258 {
		name = "windows-" + strconv.Itoa(int(cp))
	}
	codec, err := htmlindex.Get(name)
	if err != nil {
		return "", fmt.Errorf("unsupported VBA code page %d", cp)
	}
	decoded, err := codec.NewDecoder().Bytes(data)
	return string(decoded), err
}
