// Command gen regenerates the spreadsheet fixtures.
// Run from the repository root with go run ./internal/sheet/testdata/gen.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

const fixtureDir = "internal/core/sheet/testdata"

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	f := excelize.NewFile()
	defer f.Close()
	_, err := f.NewSheet("表 2")
	check(err)
	style, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF2CC"}},
	})
	check(err)
	check(f.SetCellValue("Sheet1", "A1", 7))
	check(f.SetCellValue("Sheet1", "B1", "007"))
	check(f.SetCellValue("Sheet1", "C1", true))
	check(f.SetCellValue("Sheet1", "A2", 14))
	check(f.SetCellFormula("Sheet1", "A2", "A1*2"))
	check(f.SetCellValue("表 2", "A1", "数据"))
	check(f.SetCellStyle("Sheet1", "A1", "A1", style))
	check(f.SetColWidth("Sheet1", "A", "A", 24))
	check(f.SetRowHeight("Sheet1", 1, 22))
	check(f.MergeCell("Sheet1", "A3", "B3"))
	check(f.SetPanes("Sheet1", &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}))
	check(f.SetColVisible("Sheet1", "F", false))

	base, err := f.WriteToBuffer()
	check(err)
	basic := writeZip("basic.xlsx", base.Bytes(), map[string]func(io.Writer, []byte) error{
		"xl/worksheets/sheet1.xml": func(out io.Writer, xml []byte) error {
			_, err := out.Write(bytes.ReplaceAll(xml, []byte(`r="A2" t="str"`), []byte(`r="A2"`)))
			return err
		},
	}, nil)

	extras := map[string]string{
		"xl/charts/chart1.xml":           `<chartSpace xmlns="http://schemas.openxmlformats.org/drawingml/2006/chart"><chart/></chartSpace>`,
		"customXml/item1.xml":            `<test xmlns="urn:onepage-office:fixture">keep this exact text.</test>`,
		"xl/vbaProject.bin":              "fixture\x00macro\xff",
		"xl/pivotTables/pivotTable1.xml": `<pivotTableDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" name="Fixture"/>`,
	}
	writeZip("unknown.xlsx", basic, map[string]func(io.Writer, []byte) error{
		"[Content_Types].xml": func(out io.Writer, xml []byte) error {
			ext := `<Override PartName="/xl/charts/chart1.xml" ContentType="application/vnd.openxmlformats-officedocument.drawingml.chart+xml"/><Override PartName="/customXml/item1.xml" ContentType="application/xml"/><Override PartName="/xl/vbaProject.bin" ContentType="application/vnd.ms-office.vbaProject"/><Override PartName="/xl/pivotTables/pivotTable1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml"/>`
			_, err := io.WriteString(out, strings.Replace(string(xml), "</Types>", ext+"</Types>", 1))
			return err
		},
	}, extras)

	empty := excelize.NewFile()
	defer empty.Close()
	blank, err := empty.WriteToBuffer()
	check(err)
	writeZip("big.xlsx", blank.Bytes(), map[string]func(io.Writer, []byte) error{
		"xl/worksheets/sheet1.xml": func(out io.Writer, _ []byte) error {
			_, err := io.WriteString(out, `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:T100000"/><sheetData>`)
			if err != nil {
				return err
			}
			// A worksheet can omit coordinates that follow sequentially.
			// This keeps the committed dense fixture under 500 KB.
			var row strings.Builder
			row.WriteString("<row>")
			for _, value := range "12345678901234567890" {
				row.WriteString("<c><v>" + string(value) + "</v></c>")
			}
			row.WriteString("</row>")
			for range 100000 {
				if _, err := io.WriteString(out, row.String()); err != nil {
					return err
				}
			}
			_, err = io.WriteString(out, "</sheetData></worksheet>")
			return err
		},
	}, nil)

	for _, name := range []string{"bom.csv", "gbk.csv", "semicolon.csv"} {
		var b bytes.Buffer
		c := csv.NewWriter(&b)
		if name == "bom.csv" {
			b.WriteString("\xef\xbb\xbf")
		}
		if name == "semicolon.csv" {
			c.Comma = ';'
		}
		check(c.WriteAll([][]string{{"名称", "序号", "备注"}, {"苹果", "1", "上\n下"}, {"橘子", "2", "完"}}))
		data := b.Bytes()
		if name == "gbk.csv" {
			data, err = simplifiedchinese.GBK.NewEncoder().Bytes(data)
			check(err)
		}
		check(os.WriteFile(filepath.Join(fixtureDir, name), data, 0644))
	}
}

func writeZip(name string, base []byte, replace map[string]func(io.Writer, []byte) error, extras map[string]string) []byte {
	z, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	check(err)
	var result bytes.Buffer
	out := zip.NewWriter(&result)
	for _, part := range z.File {
		if rewrite, ok := replace[part.Name]; ok {
			src, err := part.Open()
			check(err)
			data, err := io.ReadAll(src)
			check(err)
			check(src.Close())
			dst, err := out.Create(part.Name)
			check(err)
			check(rewrite(dst, data))
		} else {
			check(out.Copy(part))
		}
	}
	for _, key := range []string{"xl/charts/chart1.xml", "customXml/item1.xml", "xl/vbaProject.bin", "xl/pivotTables/pivotTable1.xml"} {
		if value, ok := extras[key]; ok {
			part, err := out.Create(key)
			check(err)
			_, err = io.WriteString(part, value)
			check(err)
		}
	}
	check(out.Close())
	if result.Len() > 500000 {
		log.Fatalf("%s exceeds fixture size limit: %d", name, result.Len())
	}
	check(os.WriteFile(filepath.Join(fixtureDir, name), result.Bytes(), 0644))
	return result.Bytes()
}
