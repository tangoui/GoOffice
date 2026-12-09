package cfb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestCFBRoundTrip(t *testing.T) {
	inputs := map[string][]byte{
		"WordDocument":   bytes.Repeat([]byte("Word"), 2300),
		"1Table":         bytes.Repeat([]byte{1, 2, 3}, 47),
		"Pictures/图像":    bytes.Repeat([]byte{0xca}, 4096),
		"Pictures/Empty": {},
		"Big":            bytes.Repeat([]byte{3}, 8<<20),
	}
	for _, sectorSize := range []int{512, 4096} {
		var out bytes.Buffer
		if err := Write(&out, sectorSize, inputs); err != nil {
			t.Fatal(err)
		}
		doc, err := Open(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatalf("%d-byte sectors: %v", sectorSize, err)
		}
		for name, want := range inputs {
			stream, err := doc.Stream(name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(stream)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("Stream(%q): read %d bytes, want %d, error %v", name, len(got), len(want), err)
			}
		}
		if !doc.HasStream("pictures/图像") || doc.HasStream("Pictures") {
			t.Fatal("incorrect case-insensitive stream lookup")
		}
	}
}

func TestCFBCorruptChain(t *testing.T) {
	var out bytes.Buffer
	if err := Write(&out, 512, map[string][]byte{"Main": make([]byte, 4096)}); err != nil {
		t.Fatal(err)
	}
	raw := out.Bytes()
	fat := binary.LittleEndian.Uint32(raw[76:])
	dir := binary.LittleEndian.Uint32(raw[48:])
	main := binary.LittleEndian.Uint32(raw[(int(dir)+1)*512+128+116:])
	binary.LittleEndian.PutUint32(raw[(int(fat)+1)*512+int(main)*4:], main)
	if _, err := Open(bytes.NewReader(raw), int64(len(raw))); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("cyclic stream: %v", err)
	}
}

func FuzzCFBRead(f *testing.F) {
	f.Add([]byte{})
	var out bytes.Buffer
	if err := Write(&out, 512, map[string][]byte{"Main": []byte("mini stream")}); err != nil {
		f.Fatal(err)
	}
	f.Add(out.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Open(bytes.NewReader(data), int64(len(data)))
		if err == nil {
			if stream, err := doc.Stream("Main"); err == nil {
				_, _ = io.Copy(io.Discard, stream)
			}
		}
	})
}
