// Package cfb reads and writes the Compound File Binary format (MS-CFB).
package cfb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
)

const (
	Signature = "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"

	freeSector  = 0xffffffff
	endOfChain  = 0xfffffffe
	fatSector   = 0xfffffffd
	difatSector = 0xfffffffc
	miniCutoff  = 4096
	miniSize    = 64
	entrySize   = 128

	storageType = 1
	streamType  = 2
	rootType    = 5
)

var (
	ErrCorrupt = errors.New("damaged compound document")
	ErrStream  = errors.New("compound document stream not found")
)

var order = binary.LittleEndian

type File struct {
	source     io.ReaderAt
	sectorSize int
	sectors    int
	fat        []uint32
	miniFAT    []uint32
	rootStream *Stream
	streams    map[string]*Stream
}

// Open checks the FAT, directory and stream chains against the physical file.
// Stream contents are read on demand from source.
func Open(source io.ReaderAt, size int64) (*File, error) {
	var header [512]byte
	if size < int64(len(header)) {
		return nil, corrupt("missing header")
	}
	if _, err := source.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	major, shift := order.Uint16(header[26:]), order.Uint16(header[30:])
	if string(header[:8]) != Signature || order.Uint16(header[28:]) != 0xfffe ||
		order.Uint16(header[32:]) != 6 || order.Uint32(header[56:]) != miniCutoff ||
		!((major == 3 && shift == 9) || (major == 4 && shift == 12)) {
		return nil, corrupt("invalid header")
	}
	sectorSize := 1 << shift
	total := size/int64(sectorSize) - 1
	if size%int64(sectorSize) != 0 || total < 1 || total >= difatSector || int64(int(total)) != total {
		return nil, corrupt("invalid file size")
	}
	f := &File{source: source, sectorSize: sectorSize, sectors: int(total), streams: make(map[string]*Stream)}
	used := make([]bool, f.sectors)
	if err := f.readFAT(header[:], used); err != nil {
		return nil, err
	}
	dirCount := int64(order.Uint32(header[40:]))
	if major == 3 {
		dirCount = -1
	}
	dir, err := chain(f.fat, used, order.Uint32(header[48:]), dirCount)
	if err != nil || len(dir) == 0 {
		return nil, corrupt("invalid directory chain")
	}
	mini, err := chain(f.fat, used, order.Uint32(header[60:]), int64(order.Uint32(header[64:])))
	if err != nil {
		return nil, corrupt("invalid mini FAT chain")
	}
	for _, id := range mini {
		data, err := f.readSector(id)
		if err != nil {
			return nil, err
		}
		f.miniFAT = appendWords(f.miniFAT, data)
	}
	if err := f.readDirectory(dir, used, major); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *File) readSector(id uint32) ([]byte, error) {
	if uint64(id) >= uint64(f.sectors) {
		return nil, corrupt("sector outside the file")
	}
	b := make([]byte, f.sectorSize)
	_, err := f.source.ReadAt(b, (int64(id)+1)*int64(f.sectorSize))
	return b, err
}

func appendWords(words []uint32, data []byte) []uint32 {
	for i := 0; i+4 <= len(data); i += 4 {
		words = append(words, order.Uint32(data[i:]))
	}
	return words
}

func (f *File) readFAT(header []byte, used []bool) error {
	words := f.sectorSize / 4
	numFAT, numDIFAT := int64(order.Uint32(header[44:])), int64(order.Uint32(header[72:]))
	if numFAT < 1 || numFAT+numDIFAT > int64(f.sectors) || numFAT*int64(words) < int64(f.sectors) ||
		numFAT > 109+numDIFAT*int64(words-1) || numFAT > int64(1+(f.sectors-1)/words) {
		return corrupt("invalid FAT counts")
	}
	fatIDs := make([]uint32, 0, numFAT)
	addFAT := func(data []byte) error {
		for i := 0; i < len(data); i += 4 {
			id := order.Uint32(data[i:])
			if id == freeSector {
				continue
			}
			if uint64(id) >= uint64(f.sectors) || used[id] || int64(len(fatIDs)) == numFAT {
				return corrupt("invalid FAT sector")
			}
			used[id] = true
			fatIDs = append(fatIDs, id)
		}
		return nil
	}
	if err := addFAT(header[76:]); err != nil {
		return err
	}
	difatIDs := make([]uint32, 0, numDIFAT)
	next := order.Uint32(header[68:])
	for range numDIFAT {
		if uint64(next) >= uint64(f.sectors) || used[next] {
			return corrupt("invalid DIFAT chain")
		}
		used[next] = true
		difatIDs = append(difatIDs, next)
		data, err := f.readSector(next)
		if err != nil {
			return err
		}
		if err := addFAT(data[:len(data)-4]); err != nil {
			return err
		}
		next = order.Uint32(data[len(data)-4:])
	}
	if int64(len(fatIDs)) != numFAT || (next != endOfChain && (numDIFAT != 0 || next != freeSector)) {
		return corrupt("incomplete FAT")
	}
	for _, id := range fatIDs {
		data, err := f.readSector(id)
		if err != nil {
			return err
		}
		f.fat = appendWords(f.fat, data)
	}
	// Some older producers link FAT sectors as if they were an ordinary
	// stream. The DIFAT still owns those sectors, and no data stream may
	// reference them.
	for i, id := range fatIDs {
		next := uint32(endOfChain)
		if i+1 < len(fatIDs) {
			next = fatIDs[i+1]
		}
		if f.fat[id] != fatSector && f.fat[id] != next {
			return corrupt("unmarked FAT sector")
		}
	}
	for _, id := range difatIDs {
		if f.fat[id] != difatSector {
			return corrupt("unmarked DIFAT sector")
		}
	}
	return nil
}

// A sector can only have one owner. This also detects loops without allocating
// a visited set per stream. count = -1 is reserved for the version 3 directory.
func chain(fat []uint32, used []bool, id uint32, count int64) ([]uint32, error) {
	if count == 0 && id == freeSector {
		return nil, nil
	}
	var ids []uint32
	for id != endOfChain {
		if uint64(id) >= uint64(len(used)) || uint64(id) >= uint64(len(fat)) || used[id] || int64(len(ids)) == count {
			return nil, corrupt("cyclic, shared or out-of-range sector chain")
		}
		used[id] = true
		ids = append(ids, id)
		id = fat[id]
	}
	if count >= 0 && int64(len(ids)) != count {
		return nil, corrupt("truncated sector chain")
	}
	return ids, nil
}

type directoryEntry struct {
	name               string
	kind               byte
	left, right, child uint32
	start              uint32
	size               uint64
}

func (f *File) readDirectory(ids []uint32, used []bool, major uint16) error {
	entries := make([]directoryEntry, 0, len(ids)*(f.sectorSize/entrySize))
	for _, id := range ids {
		data, err := f.readSector(id)
		if err != nil {
			return err
		}
		for pos := 0; pos < len(data); pos += entrySize {
			entry := data[pos : pos+entrySize]
			e := directoryEntry{kind: entry[66], left: order.Uint32(entry[68:]), right: order.Uint32(entry[72:]),
				child: order.Uint32(entry[76:]), start: order.Uint32(entry[116:]), size: order.Uint64(entry[120:])}
			if major == 3 {
				e.size &= 0xffffffff
			}
			if e.kind != 0 {
				nameLen := int(order.Uint16(entry[64:]))
				if nameLen < 4 || nameLen > 64 || nameLen%2 != 0 || order.Uint16(entry[nameLen-2:]) != 0 {
					return corrupt("invalid directory name")
				}
				units := make([]uint16, 0, nameLen/2-1)
				for i := 0; i < nameLen-2; i += 2 {
					units = append(units, order.Uint16(entry[i:]))
				}
				e.name = string(utf16.Decode(units))
				if strings.ContainsAny(e.name, "\x00/\\:!") {
					return corrupt("invalid directory name")
				}
			}
			entries = append(entries, e)
		}
	}
	root := entries[0]
	if root.kind != rootType {
		return corrupt("missing root directory")
	}
	var err error
	f.rootStream, err = f.makeStream(root, used, nil, false)
	if err != nil {
		return err
	}
	miniCount := min(uint64(len(f.miniFAT)), root.size/miniSize)
	miniUsed := make([]bool, int(miniCount))
	type visit struct {
		id     uint32
		prefix string
	}
	pending := []visit{{id: root.child}}
	visited := make([]bool, len(entries))
	visited[0] = true
	names := make(map[string]bool)
	for len(pending) > 0 {
		v := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if v.id == freeSector {
			continue
		}
		if uint64(v.id) >= uint64(len(entries)) || visited[v.id] {
			return corrupt("cyclic or invalid directory tree")
		}
		visited[v.id] = true
		e := entries[v.id]
		name := v.prefix + strings.ToUpper(e.name)
		if len(name) > 8192 || names[name] {
			return corrupt("invalid directory path")
		}
		names[name] = true
		pending = append(pending, visit{e.left, v.prefix}, visit{e.right, v.prefix})
		switch e.kind {
		case storageType:
			pending = append(pending, visit{e.child, name + "/"})
		case streamType:
			f.streams[name], err = f.makeStream(e, used, miniUsed, e.size < miniCutoff)
			if err != nil {
				return fmt.Errorf("%s: %w", e.name, err)
			}
		default:
			return corrupt("invalid directory object")
		}
	}
	return nil
}

func (f *File) makeStream(e directoryEntry, used, miniUsed []bool, mini bool) (*Stream, error) {
	unit := f.sectorSize
	fat := f.fat
	if mini {
		unit, fat, used = miniSize, f.miniFAT, miniUsed
	}
	if e.size > uint64(unit)*uint64(len(used)) {
		return nil, corrupt("oversized stream")
	}
	ids, err := chain(fat, used, e.start, int64(blocks(e.size, unit)))
	if err != nil {
		return nil, err
	}
	return &Stream{file: f, ids: ids, size: int64(e.size), unit: unit, mini: mini}, nil
}

func (f *File) HasStream(path string) bool {
	return f.streams[strings.ToUpper(path)] != nil
}

func (f *File) Stream(path string) (*io.SectionReader, error) {
	s := f.streams[strings.ToUpper(path)]
	if s == nil {
		return nil, fmt.Errorf("%w: %s", ErrStream, path)
	}
	return io.NewSectionReader(s, 0, s.size), nil
}

type Stream struct {
	file *File
	ids  []uint32
	size int64
	unit int
	mini bool
}

func (s *Stream) ReadAt(dst []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative compound stream offset")
	}
	if len(dst) == 0 {
		return 0, nil
	}
	if off >= s.size {
		return 0, io.EOF
	}
	want := len(dst)
	dst = dst[:min(int64(want), s.size-off)]
	var copied int
	for len(dst) > 0 {
		id, within := s.ids[off/int64(s.unit)], off%int64(s.unit)
		n := min(int64(len(dst)), int64(s.unit)-within)
		source, base := s.file.source, (int64(id)+1)*int64(s.unit)
		if s.mini {
			source, base = s.file.rootStream, int64(id)*miniSize
		} else {
			// A contiguous chain can be fetched with one physical read.
			last := off/int64(s.unit) + 1
			for n < int64(len(dst)) && last < int64(len(s.ids)) && s.ids[last] == s.ids[last-1]+1 {
				n = min(int64(len(dst)), n+int64(s.unit))
				last++
			}
		}
		read, err := source.ReadAt(dst[:n], base+within)
		copied += read
		if read != int(n) {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return copied, err
		}
		dst, off = dst[n:], off+n
	}
	if copied < want {
		return copied, io.EOF
	}
	return copied, nil
}

func blocks(size uint64, unit int) int {
	if size == 0 {
		return 0
	}
	return int((size-1)/uint64(unit) + 1)
}

func corrupt(detail string) error {
	return fmt.Errorf("%w: %s", ErrCorrupt, detail)
}
