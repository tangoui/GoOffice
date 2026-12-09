// Package chinesetype converts Han text using bundled offline dictionaries.
package chinesetype

import (
	"bufio"
	"compress/gzip"
	"embed"
	"fmt"
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

//go:embed dict/*.gz
var dictionaries embed.FS

type lexicon struct {
	words map[string]string
	width int
}

var cached sync.Map

func dictionary(name string) (*lexicon, error) {
	if item, ok := cached.Load(name); ok {
		return item.(*lexicon), nil
	}
	file, err := dictionaries.Open("dict/" + name + ".txt.gz")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	words := &lexicon{words: map[string]string{}}
	lines := bufio.NewScanner(reader)
	for lines.Scan() {
		row := lines.Text()
		if strings.HasPrefix(row, "#") {
			continue
		}
		key, value, ok := strings.Cut(row, "\t")
		if name == "PinyinPhrases" {
			key, value, ok = strings.Cut(row, ": ")
		} else {
			value, _, _ = strings.Cut(value, " ")
		}
		if ok && key != "" && value != "" {
			if _, exists := words.words[key]; !exists {
				words.words[key] = value
			}
			words.width = max(words.width, len([]rune(key)))
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	item, _ := cached.LoadOrStore(name, words)
	return item.(*lexicon), nil
}

type dictionarySpec struct {
	name    string
	reverse bool
}

func (d *lexicon) match(text []rune) (string, int) {
	for width := min(len(text), d.width); width > 0; width-- {
		if translated, ok := d.words[string(text[:width])]; ok {
			return translated, width
		}
	}
	return "", 0
}

func reverseDictionary(name string) (*lexicon, error) {
	if item, ok := cached.Load(name + "Reverse"); ok {
		return item.(*lexicon), nil
	}
	original, err := dictionary(name)
	if err != nil {
		return nil, err
	}
	out := &lexicon{words: map[string]string{}}
	for key, value := range original.words {
		if before, ok := out.words[value]; !ok || key < before {
			out.words[value] = key
		}
		out.width = max(out.width, len([]rune(value)))
	}
	item, _ := cached.LoadOrStore(name+"Reverse", out)
	return item.(*lexicon), nil
}

var simplifiedToTraditional = []dictionarySpec{{name: "STPhrases"}, {name: "STCharacters"}}
var traditionalToSimplified = []dictionarySpec{{name: "TSPhrases"}, {name: "TSCharacters"}}
var taiwanTerms = []dictionarySpec{{name: "TWPhrasesIT"}, {name: "TWPhrasesName"}, {name: "TWPhrasesOther"}}
var taiwanTermsReverse = []dictionarySpec{{"TWPhrasesIT", true}, {"TWPhrasesName", true}, {"TWPhrasesOther", true}}

func Convert(mode, text string) (string, error) {
	var chain [][]dictionarySpec
	switch mode {
	case "s2t":
		chain = [][]dictionarySpec{simplifiedToTraditional}
	case "s2tw":
		chain = [][]dictionarySpec{simplifiedToTraditional, taiwanTerms, {{name: "TWVariants"}}}
	case "s2hk":
		chain = [][]dictionarySpec{simplifiedToTraditional, {{name: "HKVariants"}}}
	case "t2s":
		chain = [][]dictionarySpec{traditionalToSimplified}
	case "tw2s":
		chain = [][]dictionarySpec{{{name: "TWVariantsRevPhrases"}, {"TWVariants", true}}, taiwanTermsReverse, traditionalToSimplified}
	case "hk2s":
		chain = [][]dictionarySpec{{{name: "HKVariantsRevPhrases"}, {"HKVariants", true}}, traditionalToSimplified}
	default:
		return "", fmt.Errorf("unsupported Chinese conversion %q", mode)
	}
	for _, stage := range chain {
		dicts := make([]*lexicon, 0, len(stage))
		for _, spec := range stage {
			read := dictionary
			if spec.reverse {
				read = reverseDictionary
			}
			lex, err := read(spec.name)
			if err != nil {
				return "", err
			}
			dicts = append(dicts, lex)
		}
		var output strings.Builder
		output.Grow(len(text))
		runes := []rune(text)
		for len(runes) > 0 {
			value, size := "", 0
			for _, lex := range dicts {
				if entry, width := lex.match(runes); width > size {
					value, size = entry, width
				}
			}
			if size == 0 {
				output.WriteRune(runes[0])
				size = 1
			} else {
				output.WriteString(value)
			}
			runes = runes[size:]
		}
		text = output.String()
	}
	return text, nil
}

// Pinyin uses the longest matching phrase, then the default Mandarin reading
// for any remaining Han characters. Non-Han text keeps its original value.
func Pinyin(text string) string {
	phrases, _ := dictionary("PinyinPhrases")
	args := pinyin.NewArgs()
	args.Style = pinyin.Tone
	args.Fallback = func(r rune, _ pinyin.Args) []string { return []string{string(r)} }
	var syllables []string
	runes := []rune(text)
	for len(runes) > 0 {
		if !unicode.Is(unicode.Han, runes[0]) {
			syllables = append(syllables, string(runes[0]))
			runes = runes[1:]
			continue
		}
		if phrases != nil {
			if value, width := phrases.match(runes); width > 0 {
				syllables = append(syllables, value)
				runes = runes[width:]
				continue
			}
		}
		syllables = append(syllables, pinyin.LazyPinyin(string(runes[0]), args)...)
		runes = runes[1:]
	}
	return strings.Join(syllables, " ")
}
