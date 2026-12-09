// Package officeart handles the shared OfficeArt binary record encoding.
package officeart

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
)

var order = binary.LittleEndian

type Record struct {
	Version  uint8
	Instance uint16
	Type     uint16
	Data     []byte
}

func Next(data []byte) (Record, []byte, error) {
	if len(data) < 8 || uint64(order.Uint32(data[4:])) > uint64(len(data)-8) {
		return Record{}, nil, fmt.Errorf("truncated OfficeArt record")
	}
	size := int(order.Uint32(data[4:])) + 8
	info := order.Uint16(data)
	return Record{uint8(info & 15), info >> 4, order.Uint16(data[2:]), data[8:size]}, data[size:], nil
}

type Picture struct {
	Data []byte
	Ext  string
}

// Blip decodes an embedded OfficeArt bitmap or metafile.
func (r Record) Blip() Picture {
	switch r.Type {
	case 0xf018, 0xf019, 0xf01a:
		return r.metafile()
	case 0xf01b, 0xf01c, 0xf01d, 0xf01e, 0xf01f, 0xf029, 0xf02a:
		at := 17 + int(r.Instance&1)*16
		if at >= len(r.Data) {
			return Picture{}
		}
		b := r.Data[at:]
		switch {
		case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
			return Picture{b, "png"}
		case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
			return Picture{b, "jpeg"}
		case bytes.HasPrefix(b, []byte("GIF8")):
			return Picture{b, "gif"}
		case bytes.HasPrefix(b, []byte("II\x2a\x00")), bytes.HasPrefix(b, []byte("MM\x00\x2a")):
			return Picture{b, "tiff"}
		case bytes.HasPrefix(b, []byte("BM")):
			return Picture{b, "bmp"}
		case r.Type == 0xf01f:
			return dibPicture(b)
		}
	}
	return Picture{}
}

func (r Record) metafile() Picture {
	start := 16 + int(r.Instance&1)*16
	if len(r.Data) < start+34 {
		return Picture{}
	}
	info := r.Data[start:]
	size, saved := uint64(order.Uint32(info)), uint64(order.Uint32(info[28:]))
	if size == 0 || size > 64<<20 || saved > uint64(len(info)-34) {
		return Picture{}
	}
	b := info[34 : 34+saved]
	if info[32] == 0 {
		reader, err := zlib.NewReader(bytes.NewReader(b))
		if err != nil {
			return Picture{}
		}
		defer reader.Close()
		b, err = io.ReadAll(io.LimitReader(reader, int64(size)+1))
		if err != nil || uint64(len(b)) != size {
			return Picture{}
		}
	} else if info[32] != 0xfe || uint64(len(b)) != size {
		return Picture{}
	}
	switch r.Type {
	case 0xf018:
		return Picture{b, "emf"}
	case 0xf019:
		return Picture{b, "wmf"}
	default:
		return Picture{}
	}
}

func dibPicture(b []byte) Picture {
	if len(b) < 40 || order.Uint32(b) != 40 || order.Uint32(b[16:]) != 0 {
		return Picture{}
	}
	colors, depth := uint64(order.Uint32(b[32:])), order.Uint16(b[14:])
	if colors == 0 && depth > 0 && depth <= 8 {
		colors = 1 << depth
	}
	at := uint64(40) + colors*4
	if at >= uint64(len(b)) || uint64(len(b)) > 0xffffffff-14 {
		return Picture{}
	}
	result := make([]byte, 14, 14+len(b))
	copy(result, "BM")
	order.PutUint32(result[2:], uint32(len(b))+14)
	order.PutUint32(result[10:], uint32(at)+14)
	return Picture{append(result, b...), "bmp"}
}

// EmbeddedPicture finds the first decodable blip in a sequence of OfficeArt
// records, including embedded blips following a BSE header.
func EmbeddedPicture(data []byte) Picture {
	return findPicture(data, 0)
}

func findPicture(data []byte, depth int) Picture {
	if depth > 16 {
		return Picture{}
	}
	for len(data) > 0 {
		r, rest, err := Next(data)
		if err != nil {
			return Picture{}
		}
		data = rest
		if picture := r.Blip(); picture.Data != nil {
			return picture
		}
		switch {
		case r.Version == 15:
			if picture := findPicture(r.Data, depth+1); picture.Data != nil {
				return picture
			}
		case r.Type == 0xf007 && len(r.Data) >= 36:
			start := 36 + int(r.Data[33])
			if start < len(r.Data) {
				if picture := findPicture(r.Data[start:], depth+1); picture.Data != nil {
					return picture
				}
			}
		}
	}
	return Picture{}
}
