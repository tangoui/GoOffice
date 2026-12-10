package mailmerge

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

func TestMailMergeFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recipients.csv")
	if err := os.WriteFile(path, []byte("Name,City\n\"Doe, Jane\",Paris\nJohn,Berlin\n"), 0600); err != nil {
		t.Fatal(err)
	}
	recipients, err := Open(context.Background(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recipients.Fields, []string{"Name", "City"}) || !slices.Equal(recipients.Filter("city", "PAR"), []int{0}) {
		t.Fatalf("recipients = %+v", recipients)
	}
	word := mergeTemplate()
	preview, err := word.MergeRecords(context.Background(), []map[string]string{recipients.Records[0]})
	if err != nil || preview.Body[0].(*docx.Paragraph).Text() != "Hello Doe, Jane" {
		t.Fatalf("merge field preview: %v, %v", preview, err)
	}
	if word.Body[0].(*docx.Paragraph).Text() != "Hello «Name»" {
		t.Fatal("preview mutated the template")
	}
}

func TestMailMergeOutputs(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	doc := mergeTemplate()
	if err := doc.SetHeaderFooter(0, "default", false, []docx.Block{
		&docx.Paragraph{Inlines: []docx.Inline{docx.NewMergeField("Name", docx.RunProps{})}},
	}); err != nil {
		t.Fatal(err)
	}
	records := []map[string]string{{"Name": "Alice"}, {"Name": "Bob"}}
	combined, err := doc.MergeRecords(ctx, records)
	if err != nil {
		t.Fatal(err)
	}
	if len(combined.Body) != 2 || !combined.Body[1].(*docx.Paragraph).Props.PageBreakBefore {
		t.Fatalf("records are not separated by a page: %+v", combined.Body)
	}
	for index, section := range combined.Sections {
		head := combined.Headers[section.HeaderRefs["default"]]
		if len(head) != 1 || head[0].(*docx.Paragraph).Text() != records[index]["Name"] {
			t.Fatalf("header for recipient %d = %+v", index, head)
		}
	}
	path := filepath.Join(dir, "combined.docx")
	if err := combined.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := SaveSeparate(ctx, doc, records, dir, "Letter"); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Letter-001.docx", "Letter-002.docx"} {
		out, err := docx.Open(ctx, filepath.Join(dir, name))
		if err != nil || out.Body[0].(*docx.Paragraph).Text() != "Hello "+records[i]["Name"] {
			t.Fatalf("unexpected output %s: %v", name, err)
		}
	}
	if err := SaveSeparate(ctx, doc, records, dir, "Letter"); err == nil {
		t.Fatal("existing recipient files must never be overwritten")
	}
}

func mergeTemplate() *docx.Document {
	doc := docx.New()
	doc.ReplaceBlocks(0, 0, []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{
		&docx.Run{Text: "Hello "}, docx.NewMergeField("Name", docx.RunProps{Bold: true}),
	}}})
	return doc
}
