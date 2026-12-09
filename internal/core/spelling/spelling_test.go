package spelling

import "testing"

func TestEnglishMisspellings(t *testing.T) {
	text := "正确的 document, an example with mispelled words."
	mistakes := Check(text)
	if len(mistakes) != 1 || mistakes[0].Word != "mispelled" ||
		string([]rune(text)[mistakes[0].Start:mistakes[0].End]) != "mispelled" {
		t.Fatalf("wrong spelling results: %+v", mistakes)
	}
	if !Known("spelled") || Known("mispelled") {
		t.Fatal("dictionary lookup failed")
	}
}
