package xmlx

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeRoundTrip(t *testing.T) {
	for _, name := range []string{"basic.docx", "ext.docx", "big.docx", "basic.pptx", "ext.pptx"} {
		t.Run(name, func(t *testing.T) {
			z, err := zip.OpenReader(filepath.Join("..", "testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			for _, member := range z.File {
				if !strings.HasSuffix(member.Name, ".xml") && !strings.HasSuffix(member.Name, ".rels") {
					continue
				}
				r, err := member.Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(r)
				r.Close()
				if err != nil {
					t.Fatal(err)
				}
				n, err := Parse(data)
				if err != nil {
					t.Fatalf("%s: %v", member.Name, err)
				}
				var out bytes.Buffer
				if err := n.Encode(&out); err != nil {
					t.Fatal(err)
				}
				a, err := Canonical(data)
				if err != nil {
					t.Fatal(err)
				}
				b, err := Canonical(out.Bytes())
				if err != nil || !bytes.Equal(a, b) || !bytes.Equal(data, out.Bytes()) {
					t.Fatalf("%s: round trip changed XML (%v)", member.Name, err)
				}
			}
		})
	}
}

func TestPreserveSpace(t *testing.T) {
	n, err := Parse([]byte(`<w:t xmlns:w="urn:word" xml:space="preserve">  x &amp; y  </w:t>`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Name.Space != "w" || n.Namespace() != "urn:word" || n.Content() != "  x & y  " {
		t.Fatalf("unexpected parsed node: %+v", n)
	}
	n.SetText("  revised <text>  ")
	var out bytes.Buffer
	if err := n.Encode(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != `<w:t xmlns:w="urn:word" xml:space="preserve">  revised &lt;text&gt;  </w:t>` {
		t.Fatal(out.String())
	}
}

func TestCanonicalPrefixesAndAttributes(t *testing.T) {
	a, err := Canonical([]byte(`<p:t xmlns:p="urn:test" a="1" b="2"><p:x/></p:t>`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Canonical([]byte(`<t b="2" a="1" xmlns="urn:test"><x></x></t>`))
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("canonical forms differ: %q, %q, %v", a, b, err)
	}
}

func TestEditedAttributeKeepsOriginalUnknownSpelling(t *testing.T) {
	n, err := Parse([]byte(`<w:t xmlns:w='urn:word' xmlns:x='urn:ext'  x:a = 'one&#x20;two' w:val="old">unchanged</w:t>`))
	if err != nil {
		t.Fatal(err)
	}
	n.SetAttr("urn:word", "w", "val", "new")
	var out bytes.Buffer
	if err := n.Encode(&out); err != nil {
		t.Fatal(err)
	}
	want := `<w:t xmlns:w='urn:word' xmlns:x='urn:ext'  x:a = 'one&#x20;two' w:val="new">unchanged</w:t>`
	if out.String() != want {
		t.Fatalf("got %s, want %s", out.String(), want)
	}
}
