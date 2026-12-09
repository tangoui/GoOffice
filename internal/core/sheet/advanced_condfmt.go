package sheet

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Excelize indexes formats by sqref and returns only the last core group
// for each key. Read a compact in-memory copy with each group's rules joined
// so repeated sqrefs remain visible without rewriting the original workbook.
func mergedConditionalFormats(data []byte) (map[string][]excelize.ConditionalFormatOptions, error) {
	type group struct {
		head, tail []byte
		rules      [][]byte
	}
	groups := make(map[string]*group)
	var order []string
	var root, tail, extensions []byte
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		start := decoder.InputOffset()
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch element := token.(type) {
		case xml.StartElement:
			open := decoder.InputOffset()
			switch element.Name.Local {
			case "worksheet":
				root = data[start:open]
			case "conditionalFormatting":
				key := strings.Join(strings.Fields(attribute(element.Attr, "sqref")), " ")
				var contents struct {
					XML string `xml:",innerxml"`
				}
				if err := decoder.DecodeElement(&contents, &element); err != nil {
					return nil, err
				}
				end := open + int64(len(contents.XML))
				g := groups[key]
				if g == nil {
					g = &group{head: data[start:open], tail: data[end:decoder.InputOffset()]}
					groups[key] = g
					order = append(order, key)
				}
				g.rules = append(g.rules, data[open:end])
			case "extLst":
				if err := decoder.Skip(); err != nil {
					return nil, err
				}
				extensions = data[start:decoder.InputOffset()]
			default:
				if err := decoder.Skip(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if element.Name.Local == "worksheet" {
				tail = data[start:decoder.InputOffset()]
			}
		}
	}
	var compact bytes.Buffer
	compact.Write(root)
	for _, key := range order {
		g := groups[key]
		compact.Write(g.head)
		for _, rules := range g.rules {
			compact.Write(rules)
		}
		compact.Write(g.tail)
	}
	compact.Write(extensions)
	compact.Write(tail)
	f := excelize.NewFile()
	defer f.Close()
	const sheetPart = "xl/worksheets/sheet1.xml"
	f.Pkg.Store(sheetPart, compact.Bytes())
	f.Sheet.Delete(sheetPart)
	return f.GetConditionalFormats("Sheet1")
}
