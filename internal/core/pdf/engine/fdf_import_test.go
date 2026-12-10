package engine_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

const xfdfComments = `<?xml version="1.0" encoding="UTF-8"?>
<xfdf xmlns="http://ns.adobe.com/xfdf/"><annots>
<text page="0" rect="70,500,85,515" name="r1" title="审阅者" inreplyto="mark"><contents>请复核</contents></text>
<highlight page="0" rect="50,500,140,520" coords="50,520,140,520,50,500,140,500" name="mark" title="作者" color="#FFCC00"><contents>重点</contents></highlight>
<ink page="1" rect="50,500,85,520" name="ink" color="#0066CC" width="2"><inklist><gesture>52,502;65,515;83,505</gesture></inklist></ink>
</annots></xfdf>`

func TestAnnotationXFDFAndFDFRoundTrip(t *testing.T) {
	ctx := t.Context()
	base := open(t, "simple")
	data, err := engine.ImportXFDF(ctx, base, strings.NewReader(xfdfComments))
	if err != nil {
		t.Fatal(err)
	}
	source, err := engine.OpenDerived(ctx, base, data)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	exported, err := engine.ExportFDF(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	data, err = engine.ImportFDF(ctx, base, bytes.NewReader(exported))
	if err != nil {
		t.Fatal(err)
	}
	imported, err := engine.OpenDerived(ctx, base, data)
	if err != nil {
		t.Fatal(err)
	}
	defer imported.Close()
	path := filepath.Join(t.TempDir(), "comments.pdf")
	if err := imported.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, path, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	notes, err := reopened.Annotations(ctx, 0)
	if err != nil || len(notes) != 1 || notes[0].Type != "highlight" || notes[0].Contents != "重点" ||
		len(notes[0].QuadRects) != 1 || len(notes[0].Replies) != 1 || notes[0].Replies[0].Text != "请复核" {
		t.Fatalf("highlight = %+v, %v", notes, err)
	}
	ink, err := reopened.Annotations(ctx, 1)
	if err != nil || len(ink) != 1 || len(ink[0].Ink) != 1 || len(ink[0].Ink[0]) != 3 || ink[0].Width != 2 {
		t.Fatalf("ink = %+v, %v", ink, err)
	}
}
