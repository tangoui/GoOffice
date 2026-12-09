package fidelity

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
)

func TestCorpusManifestValid(t *testing.T) {
	f, err := os.Open("corpus.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	entries, err := ReadManifest(f)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, e := range entries {
		counts[e.Format()]++
	}
	for _, ext := range []string{"docx", "xlsx", "pptx", "pdf"} {
		if counts[ext] < 100 {
			t.Errorf("%s corpus has %d files", ext, counts[ext])
		}
	}
}

func TestManifestRejectsTraversalAndDuplicateContent(t *testing.T) {
	hash := strings.Repeat("a", 64)
	header := "path\tsha256\tlicense\tsource\n"
	line := "\t" + hash + "\tApache-2.0\thttps://example.org/example\n"
	for _, rows := range []string{"../outside.docx" + line, "a.docx" + line + "b.docx" + line} {
		if _, err := ReadManifest(strings.NewReader(header + rows)); err == nil {
			t.Fatalf("accepted %q", rows)
		}
	}
}

func TestPageSimilarityDetectsBlankAndShiftedText(t *testing.T) {
	makePage := func(start int) *image.Gray {
		im := image.NewGray(image.Rect(0, 0, 400, 400))
		for i := range im.Pix {
			im.Pix[i] = 255
		}
		if start >= 0 {
			for x := start; x < start+80; x++ {
				for y := 100; y < 120; y++ {
					im.SetGray(x, y, color.Gray{})
				}
			}
		}
		return im
	}
	a := makePage(100)
	if got := PageSimilarity(a, a); got != 1 {
		t.Fatalf("identical score %g", got)
	}
	if got := PageSimilarity(a, makePage(-1)); got != 0 {
		t.Fatalf("blank score %g", got)
	}
	if got := PageSimilarity(a, makePage(130)); got <= 0 || got >= .8 {
		t.Fatalf("shifted score %g", got)
	}
}
