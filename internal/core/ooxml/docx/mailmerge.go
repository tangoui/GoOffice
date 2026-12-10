package docx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/opc"
)

func NewMergeField(name string, props RunProps) *Field {
	return &Field{Kind: "simple", Instruction: " MERGEFIELD \"" + strings.ReplaceAll(name, "\"", "\\\"") + "\" ",
		Inlines: []Inline{&Run{Text: "«" + name + "»", Props: props}}}
}

func mergeFieldName(instruction string) string {
	text := strings.TrimSpace(instruction)
	name, text, ok := strings.Cut(text, " ")
	if !ok || !strings.EqualFold(name, "MERGEFIELD") {
		return ""
	}
	text = strings.TrimSpace(text)
	if rest, quoted := strings.CutPrefix(text, "\""); quoted {
		var out strings.Builder
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == '\\' && i+1 < len(rest) && rest[i+1] == '"':
				i++
				out.WriteByte('"')
			case rest[i] == '"':
				return out.String()
			default:
				out.WriteByte(rest[i])
			}
		}
		return ""
	}
	name, _, _ = strings.Cut(text, " ")
	return name
}

// MergeRecords clones the package and substitutes the body, header and footer
// fields in each recipient's section.
func (d *Document) MergeRecords(ctx context.Context, records []map[string]string) (*Document, error) {
	if len(records) == 0 {
		return nil, errors.New("no mail merge recipients selected")
	}
	if err := d.prepareSave(ctx); err != nil {
		return nil, err
	}
	var encoded bytes.Buffer
	if err := d.pkg.SaveContext(ctx, &encoded); err != nil {
		return nil, err
	}
	copyDoc := func() (*Document, error) {
		p, err := opc.OpenContext(ctx, bytes.NewReader(encoded.Bytes()), int64(encoded.Len()))
		if err != nil {
			return nil, err
		}
		return readDocumentPackage(ctx, p)
	}
	out, err := copyDoc()
	if err != nil {
		return nil, err
	}
	mergeRecord(out, records[0])
	if len(records) == 1 {
		return out, nil
	}
	originalCount := len(out.Body)
	body := slices.Clone(out.Body)
	sections := slices.Clone(out.Sections)
	for index, record := range records[1:] {
		copy, err := copyDoc()
		if err != nil {
			return nil, err
		}
		mergeRecord(copy, record)
		if err := out.mergeRecordHeaders(ctx, copy, index+2); err != nil {
			return nil, err
		}
		if len(body) > 0 {
			if _, ok := body[len(body)-1].(*Paragraph); !ok {
				body = append(body, &Paragraph{})
			}
		}
		for i := range sections {
			if sections[i].EndBlock == 0 {
				sections[i].EndBlock = len(body)
			}
		}
		if len(copy.Body) > 0 {
			if p, ok := copy.Body[0].(*Paragraph); ok {
				p.Props.PageBreakBefore = true
				p.state.touch()
			} else {
				body = append(body, &Paragraph{Props: ParaProps{PageBreakBefore: true}})
			}
		}
		for _, section := range copy.Sections {
			if section.EndBlock > 0 {
				section.EndBlock += len(body)
			}
			sections = append(sections, section)
		}
		body = append(body, copy.Body...)
	}
	out.ReplaceBlocks(0, originalCount, body)
	out.SetSections(sections)
	return out, nil
}

func mergeRecord(doc *Document, record map[string]string) {
	mergeBlocks(doc, doc.Body, record)
	for _, groups := range []map[string][]Block{doc.Headers, doc.Footers} {
		for _, blocks := range groups {
			mergeBlocks(doc, blocks, record)
		}
	}
}

func (d *Document) mergeRecordHeaders(ctx context.Context, copy *Document, number int) error {
	if len(copy.Headers)+len(copy.Footers) == 0 {
		return nil
	}
	if err := copy.prepareSave(ctx); err != nil {
		return err
	}
	moved := map[string]string{}
	for _, rel := range copy.pkg.Rels(copy.main.name) {
		kind := strings.TrimPrefix(rel.Type, copy.words.rel+"/")
		if rel.External || kind != "header" && kind != "footer" {
			continue
		}
		name := opc.Resolve(copy.main.name, rel.Target)
		source := copy.pkg.Part(name)
		if source == nil {
			return errors.New("mail merge header or footer is missing")
		}
		ext := path.Ext(name)
		base := strings.TrimSuffix(name, ext)
		newName := fmt.Sprintf("%s-merge%d%s", base, number, ext)
		for suffix := 1; d.pkg.Part(newName) != nil; suffix++ {
			newName = fmt.Sprintf("%s-merge%d-%d%s", base, number, suffix, ext)
		}
		d.pkg.AddPart(newName, source.ContentType, source.Data())
		for _, link := range copy.pkg.Rels(name) {
			d.pkg.AddRelationship(newName, link)
		}
		target := (&url.URL{Path: "/" + newName}).EscapedPath()
		id := d.pkg.AddRel(d.main.name, rel.Type, target)
		part, err := d.readPart(ctx, newName)
		if err != nil {
			return err
		}
		d.loadRelated(part, kind, id)
		moved[rel.ID] = id
	}
	for i := range copy.Sections {
		section := &copy.Sections[i]
		section.HeaderRefs = replaceMergeLinks(section.HeaderRefs, moved)
		section.FooterRefs = replaceMergeLinks(section.FooterRefs, moved)
	}
	return nil
}

func replaceMergeLinks(refs, moved map[string]string) map[string]string {
	out := maps.Clone(refs)
	for kind, old := range refs {
		if replacement := moved[old]; replacement != "" {
			out[kind] = replacement
		}
	}
	return out
}

func mergeBlocks(doc *Document, blocks []Block, record map[string]string) {
	for _, block := range blocks {
		switch block := block.(type) {
		case *Paragraph:
			if next, changed := mergeInlines(block.Inlines, record); changed {
				doc.EditParagraph(block, block.Props, next)
			}
		case *Table:
			for _, row := range block.Rows {
				for _, cell := range row.Cells {
					mergeBlocks(doc, cell.Blocks, record)
				}
			}
		case *SDT:
			mergeBlocks(doc, block.Blocks, record)
		}
	}
}

func mergeInlines(source []Inline, record map[string]string) ([]Inline, bool) {
	var result []Inline
	changed := false
	for i := 0; i < len(source); i++ {
		item := source[i]
		switch inline := item.(type) {
		case *Field:
			if name := mergeFieldName(inline.Instruction); inline.Kind == "simple" && name != "" {
				item, changed = mergedField(record, name, inline.Inlines), true
			} else if inline.Kind == "begin" {
				if name, content, end := complexMergeField(source, i); name != "" {
					item, changed, i = mergedField(record, name, content), true, end
				}
			} else if next, ok := mergeInlines(inline.Inlines, record); ok {
				copy := *inline
				copy.Inlines = next
				item, changed = &copy, true
			}
		case *Hyperlink:
			if next, ok := mergeInlines(inline.Inlines, record); ok {
				copy := *inline
				copy.Inlines = next
				item, changed = &copy, true
			}
		case *Ins:
			if next, ok := mergeInlines(inline.Inlines, record); ok {
				copy := *inline
				copy.Inlines = next
				item, changed = &copy, true
			}
		}
		result = append(result, item)
	}
	return result, changed
}

func complexMergeField(inlines []Inline, start int) (string, []Inline, int) {
	var command strings.Builder
	depth, result := 1, 0
	for i := start + 1; i < len(inlines); i++ {
		field, ok := inlines[i].(*Field)
		if !ok {
			continue
		}
		switch field.Kind {
		case "begin":
			depth++
		case "end":
			depth--
			if depth == 0 {
				if result == 0 {
					result = i
				}
				return mergeFieldName(command.String()), inlines[result:i], i
			}
		case "separate":
			if depth == 1 {
				result = i + 1
			}
		case "instruction":
			if depth == 1 && result == 0 {
				command.WriteString(field.Instruction)
			}
		}
	}
	return "", nil, start
}

func mergedField(record map[string]string, name string, original []Inline) *Run {
	text, ok := record[name]
	if !ok {
		for key, value := range record {
			if strings.EqualFold(key, name) {
				text = value
				break
			}
		}
	}
	out := &Run{Text: text}
	for _, item := range original {
		if run, ok := item.(*Run); ok {
			out.Props = run.Props
			break
		}
	}
	return out
}
