package macro

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/cfb"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/sheet"
)

func TestOVBADecompress(t *testing.T) {
	compressed := []byte{1, 5, 0xb0, 8, 'A', 'B', 'C', 3, 0x20}
	got, err := DecompressOVBA(compressed)
	if err != nil || string(got) != "ABCABCABC" {
		t.Fatalf("%q, %v", got, err)
	}
	raw := make([]byte, 4099)
	raw[0], raw[1], raw[2] = 1, 0xff, 0x3f
	copy(raw[3:], "raw")
	if got, err = DecompressOVBA(raw); err != nil || len(got) != 4096 || string(got[:3]) != "raw" {
		t.Fatalf("%d, %v", len(got), err)
	}
	for _, input := range [][]byte{nil, {3}, {1, 0}, {1, 1, 0xb0, 1, 0}, {1, 2, 0xb0, 1, 0, 0}} {
		if _, err := DecompressOVBA(input); err == nil {
			t.Errorf("accepted malformed stream %x", input)
		}
	}
}

const commonVBA = `Option Explicit
Function Twice(ByVal n As Long) As Long
    Twice = n * 2
End Function
Sub Main()
    Dim i As Long, total As Long
    total = 0
    With Worksheets("Sheet1")
        For i = 1 To 3
            .Cells(i, 1).Value = Twice(i)
            total = total + i
        Next i
        Do While i > 3
            i = i - 1
        Loop
        If i = 3 Then
            .Range("B1").Formula = "=SUM(A1:A3)"
        End If
        Select Case total
        Case 5, 6
            .Range("C1").Value = "correct"
        Case Else
            .Range("C1").Value = "wrong"
        End Select
    End With
    On Error Resume Next
    Worksheets("Missing").Range("A1").Value = 123
    On Error GoTo Recover
    Worksheets("Missing").Range("A1").Value = 123
    Exit Sub
Recover:
    If Err.Number <> 0 Then MsgBox "Done"
End Sub`

func TestVBARunsCommonMacro(t *testing.T) {
	b := sheet.NewWorkbook()
	t.Cleanup(func() { _ = b.Close() })
	result, err := RunVBA(t.Context(), commonVBA, "Main", FromWorkbook(b))
	if err != nil {
		t.Fatal(err)
	}
	if err := result.ApplyWorkbook(b); err != nil {
		t.Fatal(err)
	}
	tab := b.ActiveSheet()
	if tab.Cell(0, 0).Value.Num != 2 || tab.Cell(2, 0).Value.Num != 6 || tab.Cell(0, 1).Formula != "SUM(A1:A3)" || tab.Cell(0, 2).Value.Str != "correct" {
		t.Fatalf("unexpected edit %+v", result)
	}
	if len(result.Messages) != 1 || result.Messages[0] != "Done" || !b.Undo() || b.Undo() {
		t.Fatalf("unexpected message or history: %+v", result)
	}
}

func TestVBAUnsupportedListed(t *testing.T) {
	b := sheet.NewWorkbook()
	t.Cleanup(func() { _ = b.Close() })
	code := `Sub Main()
  Range("A1").Value = 20
  UnknownStatement 17
  Open "somefile" For Output As #1
End Sub`
	result, err := RunVBA(t.Context(), code, "Main", FromWorkbook(b))
	var unsupported *VBAUnsupportedError
	if !errors.As(err, &unsupported) || len(unsupported.Lines) != 2 || unsupported.Lines[0].Line != 3 || unsupported.Lines[1].Line != 4 || len(result.Cells) != 0 {
		t.Fatalf("unexpected validation result: %+v, %v", result, err)
	}
}

func TestVbaProjectPreservedOnSave(t *testing.T) {
	source := "Attribute VB_Name = \"Module1\"\r\nSub Main()\r\nMsgBox \"Test\"\r\nEnd Sub"
	var project bytes.Buffer
	if err := cfb.Write(&project, 512, map[string][]byte{
		"VBA/dir":     literalOVBA(testVBADirectory()),
		"VBA/Module1": append([]byte{0, 0, 0}, literalOVBA([]byte(source))...),
	}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, test := range []struct{ ext, prefix, relType string }{
		{".docm", "word", "application/vnd.ms-word.document.macroEnabled.main+xml"},
		{".xlsm", "xl", "application/vnd.ms-excel.sheet.macroEnabled.main+xml"},
	} {
		t.Run(test.ext, func(t *testing.T) {
			path := filepath.Join(dir, "source"+test.ext)
			if test.ext == ".xlsm" {
				template := sheet.NewWorkbook()
				if err := template.Save(t.Context(), path); err != nil {
					t.Fatal(err)
				}
				_ = template.Close()
			} else if err := docx.New().Save(t.Context(), path); err != nil {
				t.Fatal(err)
			}
			pkg, err := readTestVBAOPC(t, path)
			if err != nil {
				t.Fatal(err)
			}
			part := test.prefix + "/vbaProject.bin"
			pkg.AddPart(part, "application/vnd.ms-office.vbaProject", project.Bytes())
			main := "word/document.xml"
			if test.ext == ".xlsm" {
				main = "xl/workbook.xml"
			}
			rel := pkg.Part(main)
			pkg.AddPart(rel.Name, test.relType, rel.Data())
			pkg.AddRel(rel.Name, opc.VBAProjectRelationship, "vbaProject.bin")
			if err := opc.SaveFileContext(t.Context(), path, pkg); err != nil {
				t.Fatal(err)
			}
			var actual []byte
			saved := filepath.Join(dir, "saved"+test.ext)
			if test.ext == ".xlsm" {
				book, err := sheet.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = book.Close() })
				actual = book.VBAProject()
				if err := book.Do(sheet.SetCells{Sheet: book.ActiveSheet().Name(), Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 7}}}}}); err != nil {
					t.Fatal(err)
				}
				if err := book.Save(t.Context(), saved); err != nil {
					t.Fatal(err)
				}
			} else {
				word, err := docx.Open(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				actual = word.VBAProject()
				word.InsertParagraph(0, &docx.Paragraph{})
				if err := word.Save(t.Context(), saved); err != nil {
					t.Fatal(err)
				}
			}
			modules, err := ReadVBAProject(actual)
			if err != nil || len(modules) != 1 || modules[0].Source != source {
				t.Fatalf("modules: %+v, %v", modules, err)
			}
			reopened, err := readTestVBAOPC(t, saved)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(reopened.VBAProject(), project.Bytes()) {
				t.Fatal("VBA project changed during save")
			}
			if kind := reopened.Part(main).ContentType; kind != test.relType {
				t.Fatalf("main content type changed to %s", kind)
			}
		})
	}
}

func testVBADirectory() []byte {
	var data []byte
	for _, record := range []struct {
		id    uint16
		value []byte
	}{
		{1, []byte{1, 0, 0, 0}}, {2, []byte{9, 4, 0, 0}}, {0x14, []byte{9, 4, 0, 0}}, {3, []byte{0xe4, 4}},
		{0xf, []byte{1, 0}}, {0x13, []byte{0, 0}}, {0x19, []byte("Module1")}, {0x1a, []byte("Module1")},
		{0x32, []byte(strings.Join(strings.Split("Module1", ""), "\x00") + "\x00")},
		{0x31, []byte{3, 0, 0, 0}}, {0x21, nil}, {0x2b, nil}, {0x10, nil},
	} {
		data = binary.LittleEndian.AppendUint16(data, record.id)
		data = binary.LittleEndian.AppendUint32(data, uint32(len(record.value)))
		data = append(data, record.value...)
	}
	return data
}

func literalOVBA(data []byte) []byte {
	var payload []byte
	for i := 0; i < len(data); i += 8 {
		payload = append(payload, 0)
		payload = append(payload, data[i:min(i+8, len(data))]...)
	}
	out := binary.LittleEndian.AppendUint16([]byte{1}, 0xb000|uint16(len(payload)-1))
	return append(out, payload...)
}

func FuzzOVBADecompress(f *testing.F) {
	f.Add([]byte{1, 5, 0xb0, 8, 'A', 'B', 'C', 3, 0x20})
	f.Add([]byte{1, 0, 0x30})
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = DecompressOVBA(data) })
}

func readTestVBAOPC(t *testing.T, path string) (*opc.Package, error) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return opc.Open(bytes.NewReader(data), int64(len(data)))
}
