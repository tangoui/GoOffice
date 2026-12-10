package sheet

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/legacycrypto"
)

func biffFixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "biff", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readBIFFTest(t *testing.T, data []byte, options BIFFOptions) BIFFResult {
	t.Helper()
	result, err := ReadBIFF8(context.Background(), bytes.NewReader(data), int64(len(data)), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = result.Workbook.Close() })
	return result
}

func TestXlsCellsAndFormulas(t *testing.T) {
	book := readBIFFTest(t, biffFixture(t, "SimpleWithFormula.xls"), BIFFOptions{}).Workbook
	var formulas, values int
	for _, s := range book.Sheets() {
		s.Iter(wholeSheet(), func(row, col int, cell Cell) bool {
			if cell.Formula != "" {
				formulas++
			}
			if cell.Value.Kind != Empty {
				values++
			}
			return true
		})
	}
	if formulas == 0 || values == 0 {
		t.Fatalf("formulas=%d, values=%d", formulas, values)
	}
	comments := readBIFFTest(t, biffFixture(t, "comments.xls"), BIFFOptions{}).Workbook
	var count int
	for _, s := range comments.Sheets() {
		count += len(comments.SheetNotes(s.Name()))
	}
	if count == 0 {
		t.Fatal("missing legacy cell comments")
	}
}

func wholeSheet() Range {
	return Range{Start: Ref{Row: 0, Col: 0}, End: Ref{Row: MaxRows - 1, Col: MaxCols - 1}}
}

func TestXlsStylesAndMerges(t *testing.T) {
	data := makeBIFF(t, 2, 2)
	book := readBIFFTest(t, data, BIFFOptions{}).Workbook
	s := book.Sheets()[0]
	if got := book.Style(s.Cell(0, 2).StyleID).Font; !got.Bold || got.Name != "Arial" {
		t.Fatalf("imported font = %+v", got)
	}
	if len(s.Merges()) != 1 || s.Cell(1, 2).Value.Num != 2 {
		t.Fatalf("merges = %v, cell C2 = %+v", s.Merges(), s.Cell(1, 2))
	}
	if len(book.Sheets()) != 2 {
		t.Fatalf("imported %d sheets", len(book.Sheets()))
	}
}

func TestXlsEncrypted(t *testing.T) {
	for _, test := range []struct{ name, password string }{
		{"password.xls", "password"}, {"xor-encryption-abc.xls", "abc"},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := biffFixture(t, test.name)
			for _, password := range []string{"", "invalid"} {
				_, err := ReadBIFF8(context.Background(), bytes.NewReader(data), int64(len(data)), BIFFOptions{Password: password})
				want := legacycrypto.ErrWrongPassword
				if password == "" {
					want = legacycrypto.ErrPasswordRequired
				}
				if !errors.Is(err, want) {
					t.Fatalf("got %v, want %v", err, want)
				}
			}
			result := readBIFFTest(t, data, BIFFOptions{Password: test.password})
			if rows, _ := result.Workbook.Sheets()[0].Bounds(); rows == 0 {
				t.Fatal("missing decrypted cells")
			}
		})
	}
}

func TestXlsLargeStreaming(t *testing.T) {
	data := makeBIFF(t, 51000, 2)
	var observations []BIFFProgress
	result := readBIFFTest(t, data, BIFFOptions{Progress: func(p BIFFProgress) { observations = append(observations, p) }})
	rows, _ := result.Workbook.Sheets()[1].Bounds()
	if len(observations) < 10 || rows != 51000 || result.Workbook.Sheets()[1].Cell(50999, 2).Value.Num != 51000 {
		t.Fatalf("progress batches=%d, rows=%d", len(observations), rows)
	}
	for i := 1; i < len(observations); i++ {
		if observations[i].Rows < observations[i-1].Rows {
			t.Fatalf("non-monotonic progress: %v", observations)
		}
	}
}

func FuzzXlsRead(f *testing.F) {
	f.Add([]byte{})
	f.Add(makeBIFF(f, 2, 1))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := ReadBIFF8(context.Background(), bytes.NewReader(data), int64(len(data)), BIFFOptions{})
		if err == nil {
			_ = out.Workbook.Close()
		}
	})
}

// Produce a BIFF8 workbook with a formatted numeric column and a merged range.
func makeBIFF(t testing.TB, rows, sheets int) []byte {
	t.Helper()
	order := binary.LittleEndian
	add := func(out *bytes.Buffer, op uint16, data []byte) {
		var h [4]byte
		order.PutUint16(h[:], op)
		order.PutUint16(h[2:], uint16(len(data)))
		out.Write(h[:])
		out.Write(data)
	}
	bof := func(out *bytes.Buffer, kind uint16) {
		b := make([]byte, 16)
		order.PutUint16(b, 0x600)
		order.PutUint16(b[2:], kind)
		add(out, 0x809, b)
	}
	var stream bytes.Buffer
	bof(&stream, 5)
	offsets := make([]int, sheets)
	for i := range offsets {
		name := fmt.Sprintf("Sales%d", i+1)
		b := append(make([]byte, 8), name...)
		b[6] = byte(len(name))
		offsets[i] = stream.Len() + 4
		add(&stream, 0x85, b)
	}
	font := append(make([]byte, 16), "Arial"...)
	order.PutUint16(font, 220)
	order.PutUint16(font[6:], 700)
	font[14] = 5
	add(&stream, 0x31, font)
	add(&stream, 0xe0, make([]byte, 20))
	add(&stream, 0x0a, nil)
	for _, offset := range offsets {
		order.PutUint32(stream.Bytes()[offset:], uint32(stream.Len()))
		bof(&stream, 0x10)
		for i := range rows {
			var b [14]byte
			order.PutUint16(b[:], uint16(i))
			order.PutUint16(b[2:], 2)
			order.PutUint64(b[6:], math.Float64bits(float64(i+1)))
			add(&stream, 0x203, b[:])
		}
		add(&stream, 0xe5, []byte{1, 0, 0, 0, 0, 0, 0, 0, 1, 0})
		add(&stream, 0xa, nil)
	}
	var out bytes.Buffer
	if err := cfb.Write(&out, 512, map[string][]byte{"Workbook": stream.Bytes()}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestWriteBIFF8Values(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	s := book.ActiveSheet()
	values := []Value{{Kind: String, Str: "旧表格"}, {Kind: Number, Num: 3.25}, {Kind: Bool, Bool: true}}
	for col, value := range values {
		if err := book.writeCell(s, 0, col, Cell{Value: value}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "output.xls")
	if err := book.SaveBIFF8(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	imported := readBIFFTest(t, raw, BIFFOptions{}).Workbook.ActiveSheet()
	for col, value := range values {
		if got := imported.Cell(0, col).Value; got != value {
			t.Errorf("column %d = %+v, want %+v", col, got, value)
		}
	}
	if err := book.writeCell(s, 0, 1, Cell{Formula: "1+1", Value: Value{Kind: Number, Num: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveBIFF8(context.Background(), path); !errors.Is(err, ErrBIFFExport) {
		t.Fatalf("write unsupported formula: %v", err)
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, raw) {
		t.Fatal("failed export changed existing file")
	}
}

func TestXlsPictures(t *testing.T) {
	book := readBIFFTest(t, biffFixture(t, "SimpleWithImages.xls"), BIFFOptions{}).Workbook
	found := false
	for _, s := range book.Sheets() {
		for _, drawing := range book.DrawingObjects(s.Name()) {
			found = found || len(drawing.Picture) > 0
		}
	}
	if !found {
		t.Fatal("missing imported worksheet pictures")
	}
}
