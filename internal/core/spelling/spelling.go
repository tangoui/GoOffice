// Package spelling checks English words against a local dictionary.
package spelling

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed web2.txt.gz
var dictionary []byte

var words = sync.OnceValue(func() map[string]struct{} {
	r, err := gzip.NewReader(bytes.NewReader(dictionary))
	if err != nil {
		panic(err)
	}
	defer r.Close()
	list := make(map[string]struct{})
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		list[lines.Text()] = struct{}{}
	}
	if err := lines.Err(); err != nil {
		panic(err)
	}
	return list
})

type Mistake struct {
	Word       string
	Start, End int
}

func Known(word string) bool {
	word = strings.ToLower(word)
	if _, ok := words()[word]; ok {
		return true
	}
	for _, suffix := range []string{"'s", "’s", "s", "es", "ed", "ing", "ly"} {
		base, ok := strings.CutSuffix(word, suffix)
		if ok && len(base) > 2 {
			if _, known := words()[base]; known {
				return true
			}
		}
	}
	return false
}

func Check(text string) []Mistake {
	runes := []rune(text)
	var out []Mistake
	letter := func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }
	for start := 0; start < len(runes); {
		if !letter(runes[start]) {
			start++
			continue
		}
		end := start + 1
		for end < len(runes) && (letter(runes[end]) || (runes[end] == '\'' || runes[end] == '’') && end+1 < len(runes) && letter(runes[end+1])) {
			end++
		}
		word := string(runes[start:end])
		if end-start >= 3 && word != strings.ToUpper(word) && !Known(word) {
			out = append(out, Mistake{word, start, end})
		}
		start = end
	}
	return out
}
