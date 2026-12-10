package layout

import (
	"slices"
	"strconv"
	"strings"
)

// FigureTableSequence returns the caption sequence used by a TOC field.
func FigureTableSequence(instruction string) string {
	parts := fieldWords(instruction)
	if len(parts) == 0 || parts[0] != "TOC" {
		return ""
	}
	return figureSequence(parts)
}

type figureEntry struct {
	label, text string
	path        []int
	page        int
}

func figureSequence(parts []string) string {
	for i, arg := range parts {
		if strings.EqualFold(arg, "\\c") && i+1 < len(parts) {
			return strings.Trim(parts[i+1], "\"")
		}
	}
	return ""
}

// FigureTable returns the currently paginated entries for a caption sequence.
func (l *DocLayout) FigureTable(sequence string) string {
	return figureTableText(l.figures, sequence)
}

func (l *DocLayout) FigureSequences() []string {
	var names []string
	for _, entry := range l.figures {
		if !slices.Contains(names, entry.label) {
			names = append(names, entry.label)
		}
	}
	return names
}

func figureTableText(entries []figureEntry, sequence string) string {
	var rows []string
	for _, entry := range entries {
		if strings.EqualFold(entry.label, sequence) {
			rows = append(rows, entry.text+"\t"+strconv.Itoa(max(1, entry.page)))
		}
	}
	return strings.Join(rows, "\n")
}
