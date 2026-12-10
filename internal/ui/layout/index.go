package layout

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

type indexEntry struct {
	text   string
	path   []int
	offset int
	page   int
}

// IndexText groups matching terms and lists their unique one-based pages.
func (l *DocLayout) IndexText() string { return indexText(l.indexEntries) }

func indexText(entries []indexEntry) string {
	type group struct {
		name  string
		pages map[int]bool
	}
	order := make(map[string]group)
	for _, entry := range entries {
		key := strings.ToLower(entry.text)
		g := order[key]
		if g.pages == nil {
			g = group{name: entry.text, pages: make(map[int]bool)}
			order[key] = g
		}
		g.pages[max(1, entry.page)] = true
	}
	rows := make([]string, 0, len(order))
	for _, key := range slices.Sorted(maps.Keys(order)) {
		g := order[key]
		var pages []string
		for _, n := range slices.Sorted(maps.Keys(g.pages)) {
			pages = append(pages, strconv.Itoa(n))
		}
		rows = append(rows, g.name+"\t"+strings.Join(pages, ", "))
	}
	return strings.Join(rows, "\n")
}
