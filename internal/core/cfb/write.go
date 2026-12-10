package cfb

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf16"
)

type writeEntry struct {
	directoryEntry
	classID  [16]byte
	units    []uint16
	data     []byte
	children []uint32
	color    byte
}

// Write creates a compound document with 512- or 4096-byte sectors.
// Slashes in stream names separate storages from the final stream name.
func Write(w io.Writer, sectorSize int, streams map[string][]byte) error {
	return WriteWithClassID(w, sectorSize, streams, [16]byte{})
}

// WriteWithClassID sets the compound document root storage CLSID in wire order.
func WriteWithClassID(w io.Writer, sectorSize int, streams map[string][]byte, classID [16]byte) error {
	if sectorSize != 512 && sectorSize != 4096 {
		return fmt.Errorf("unsupported compound sector size: %d", sectorSize)
	}
	entries, err := buildDirectory(streams)
	if err != nil {
		return err
	}
	entries[0].classID = classID
	var miniData []byte
	var miniFAT []uint32
	for i := range entries {
		e := &entries[i]
		if e.kind == streamType && len(e.data) > 0 && len(e.data) < miniCutoff {
			n := blocks(e.size, miniSize)
			e.start = uint32(len(miniFAT))
			miniFAT, _ = allocate(miniFAT, n)
			miniData = append(miniData, e.data...)
			miniData = append(miniData, make([]byte, n*miniSize-len(e.data))...)
		}
	}
	entries[0].size = uint64(len(miniData))

	var fat []uint32
	dirCount := blocks(uint64(len(entries))*entrySize, sectorSize)
	fat, dirStart := allocate(fat, dirCount)
	perSector := sectorSize / 4
	miniFATCount := blocks(uint64(len(miniFAT))*4, sectorSize)
	fat, miniFATStart := allocate(fat, miniFATCount)
	fat, entries[0].start = allocate(fat, blocks(entries[0].size, sectorSize))
	for i := range entries {
		if e := &entries[i]; e.kind == streamType && e.size >= miniCutoff {
			fat, e.start = allocate(fat, blocks(e.size, sectorSize))
		}
	}

	base := len(fat)
	var fatCount, difatCount int
	for {
		needed := blocks(uint64(base+fatCount+difatCount)*4, sectorSize)
		nextDIFAT := blocks(uint64(max(0, needed-109)), perSector-1)
		if needed == fatCount && nextDIFAT == difatCount {
			break
		}
		fatCount, difatCount = needed, nextDIFAT
	}
	for range fatCount {
		fat = append(fat, fatSector)
	}
	difatStart := uint32(endOfChain)
	if difatCount > 0 {
		difatStart = uint32(len(fat))
		for range difatCount {
			fat = append(fat, difatSector)
		}
	}

	header := make([]byte, sectorSize)
	copy(header, Signature)
	order.PutUint16(header[24:], 0x3e)
	order.PutUint16(header[26:], 3)
	order.PutUint16(header[28:], 0xfffe)
	order.PutUint16(header[30:], 9)
	if sectorSize == 4096 {
		order.PutUint16(header[26:], 4)
		order.PutUint16(header[30:], 12)
		order.PutUint32(header[40:], uint32(dirCount))
	}
	order.PutUint16(header[32:], 6)
	order.PutUint32(header[44:], uint32(fatCount))
	order.PutUint32(header[48:], dirStart)
	order.PutUint32(header[56:], miniCutoff)
	order.PutUint32(header[60:], miniFATStart)
	order.PutUint32(header[64:], uint32(miniFATCount))
	order.PutUint32(header[68:], difatStart)
	order.PutUint32(header[72:], uint32(difatCount))
	fatIDs := make([]uint32, fatCount)
	for i := range fatIDs {
		fatIDs[i] = uint32(base + i)
	}
	writeWords(header[76:512], fatIDs, 0)
	if err := writeBytes(w, header); err != nil {
		return err
	}

	dir := make([]byte, dirCount*sectorSize)
	for i, e := range entries {
		e.encode(dir[i*entrySize : (i+1)*entrySize])
	}
	if err := writeBytes(w, dir); err != nil {
		return err
	}
	sector := make([]byte, sectorSize)
	for i := range miniFATCount {
		writeWords(sector, miniFAT, i*perSector)
		if err := writeBytes(w, sector); err != nil {
			return err
		}
	}
	zero := make([]byte, sectorSize)
	if err := writePadded(w, miniData, zero); err != nil {
		return err
	}
	for _, e := range entries {
		if e.kind == streamType && e.size >= miniCutoff {
			if err := writePadded(w, e.data, zero); err != nil {
				return err
			}
		}
	}
	for i := range fatCount {
		writeWords(sector, fat, i*perSector)
		if err := writeBytes(w, sector); err != nil {
			return err
		}
	}
	for i := range difatCount {
		writeWords(sector[:sectorSize-4], fatIDs, 109+i*(perSector-1))
		next := uint32(endOfChain)
		if i+1 < difatCount {
			next = difatStart + uint32(i) + 1
		}
		order.PutUint32(sector[sectorSize-4:], next)
		if err := writeBytes(w, sector); err != nil {
			return err
		}
	}
	return nil
}

func buildDirectory(streams map[string][]byte) ([]writeEntry, error) {
	newEntry := func(name string, kind byte) writeEntry {
		return writeEntry{
			directoryEntry: directoryEntry{name: name, kind: kind, left: freeSector, right: freeSector, child: freeSector, start: endOfChain},
			units:          utf16.Encode([]rune(name)),
			color:          1,
		}
	}
	entries := []writeEntry{newEntry("Root Entry", rootType)}
	paths := make(map[string]uint32)
	names := make([]string, 0, len(streams))
	for path := range streams {
		names = append(names, path)
	}
	slices.Sort(names)
	for _, path := range names {
		pieces := strings.Split(path, "/")
		var parent uint32
		var key string
		for i, name := range pieces {
			if len(name) == 0 || strings.ContainsAny(name, "\x00\\:!") {
				return nil, fmt.Errorf("invalid compound stream path: %q", path)
			}
			key += "/" + strings.ToUpper(name)
			kind := byte(storageType)
			if i == len(pieces)-1 {
				kind = streamType
			}
			if id, ok := paths[key]; ok {
				if kind == streamType || entries[id].kind != storageType {
					return nil, fmt.Errorf("duplicate compound path: %q", path)
				}
				parent = id
				continue
			}
			e := newEntry(name, kind)
			if len(e.units) > 31 {
				return nil, fmt.Errorf("compound object name too long: %q", name)
			}
			if kind == streamType {
				e.data = streams[path]
				e.size = uint64(len(e.data))
			}
			id := uint32(len(entries))
			paths[key] = id
			entries[parent].children = append(entries[parent].children, id)
			entries = append(entries, e)
			parent = id
		}
	}
	for i := range entries {
		children := entries[i].children
		slices.SortFunc(children, func(a, b uint32) int {
			if diff := len(entries[a].units) - len(entries[b].units); diff != 0 {
				return diff
			}
			return slices.Compare(utf16.Encode([]rune(strings.ToUpper(entries[a].name))),
				utf16.Encode([]rune(strings.ToUpper(entries[b].name))))
		})
		entries[i].child = linkSiblings(entries, children, 0, deepestLevel(len(children)))
	}
	return entries, nil
}

func deepestLevel(n int) int {
	level := 0
	for n > 1 {
		n /= 2
		level++
	}
	return level
}

func linkSiblings(entries []writeEntry, ids []uint32, level, deepest int) uint32 {
	if len(ids) == 0 {
		return freeSector
	}
	mid := len(ids) / 2
	e := &entries[ids[mid]]
	e.left = linkSiblings(entries, ids[:mid], level+1, deepest)
	e.right = linkSiblings(entries, ids[mid+1:], level+1, deepest)
	if level == deepest && level > 0 {
		e.color = 0
	}
	return ids[mid]
}

func (e writeEntry) encode(dst []byte) {
	for i, unit := range e.units {
		order.PutUint16(dst[i*2:], unit)
	}
	order.PutUint16(dst[64:], uint16((len(e.units)+1)*2))
	dst[66], dst[67] = e.kind, e.color
	order.PutUint32(dst[68:], e.left)
	order.PutUint32(dst[72:], e.right)
	order.PutUint32(dst[76:], e.child)
	copy(dst[80:96], e.classID[:])
	order.PutUint32(dst[116:], e.start)
	order.PutUint64(dst[120:], e.size)
}

func allocate(fat []uint32, count int) ([]uint32, uint32) {
	if count == 0 {
		return fat, endOfChain
	}
	start := uint32(len(fat))
	for i := 1; i < count; i++ {
		fat = append(fat, start+uint32(i))
	}
	return append(fat, endOfChain), start
}

func writeWords(dst []byte, source []uint32, start int) {
	for i := 0; i < len(dst)/4; i++ {
		word := uint32(freeSector)
		if start+i < len(source) {
			word = source[start+i]
		}
		order.PutUint32(dst[i*4:], word)
	}
}

func writePadded(w io.Writer, data, zero []byte) error {
	if err := writeBytes(w, data); err != nil {
		return err
	}
	if remaining := len(data) % len(zero); remaining != 0 {
		return writeBytes(w, zero[:len(zero)-remaining])
	}
	return nil
}

func writeBytes(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}
