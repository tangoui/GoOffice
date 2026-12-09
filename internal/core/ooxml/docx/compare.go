package docx

// CompareDocuments aligns the visible paragraphs and writes a new document
// whose insertions and deletions can be reviewed through Word's revision tools.
func CompareDocuments(original, revised *Document) *Document {
	text := func(d *Document) []string {
		var result []string
		d.walkParagraphs(func(p *Paragraph) { result = append(result, p.Text()) })
		return result
	}
	a, b := text(original), text(revised)
	result := New()
	result.SetRevisionAuthor("文档比较")
	var blocks []Block
	appendText := func(value string, kind RevisionKind) {
		run := Inline(&Run{Text: value})
		if kind != "" {
			rev := result.NewRevision(kind)
			change := Ins{ID: rev.ID, Author: rev.Author, Date: rev.Date, Inlines: []Inline{run}}
			if kind == RevisionDelete {
				deleted := Del(change)
				run = &deleted
			} else {
				run = &change
			}
		}
		blocks = append(blocks, &Paragraph{Inlines: []Inline{run}})
	}
	prefix := 0
	for prefix < min(len(a), len(b)) && a[prefix] == b[prefix] {
		appendText(a[prefix], "")
		prefix++
	}
	suffix := 0
	for suffix < min(len(a), len(b))-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	before, after := a[prefix:len(a)-suffix], b[prefix:len(b)-suffix]
	if len(before) > 0 && len(after) <= 4_000_000/len(before) {
		for i, j, width, lcs := 0, 0, len(after)+1, commonParagraphLengths(before, after); i < len(before) || j < len(after); {
			switch {
			case i < len(before) && j < len(after) && before[i] == after[j]:
				appendText(before[i], "")
				i++
				j++
			case i < len(before) && (j == len(after) || lcs[(i+1)*width+j] >= lcs[i*width+j+1]):
				appendText(before[i], RevisionDelete)
				i++
			default:
				appendText(after[j], RevisionInsert)
				j++
			}
		}
	} else {
		for _, line := range before {
			appendText(line, RevisionDelete)
		}
		for _, line := range after {
			appendText(line, RevisionInsert)
		}
	}
	for _, line := range a[len(a)-suffix:] {
		appendText(line, "")
	}
	result.ReplaceBlocks(0, len(result.Body), blocks)
	return result
}

func commonParagraphLengths(a, b []string) []int {
	width := len(b) + 1
	out := make([]int, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			match, next := i*width+j, (i+1)*width+j
			if a[i] == b[j] {
				out[match] = 1 + out[next+1]
			} else {
				out[match] = max(out[next], out[match+1])
			}
		}
	}
	return out
}
