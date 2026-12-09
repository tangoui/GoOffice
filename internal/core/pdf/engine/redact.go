package engine

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"
)

// RedactQuery selects the literal text and the optional built-in patterns.
type RedactQuery struct {
	Keyword string
	Phone   bool
	Amount  bool
}

// FindRedactions finds matches in page order and maps them to glyph rectangles.
func FindRedactions(ctx context.Context, pages int, text func(context.Context, int) (PageText, error), query RedactQuery) ([]Hit, error) {
	var patterns []string
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		patterns = append(patterns, regexp.QuoteMeta(keyword))
	}
	if query.Phone {
		patterns = append(patterns, `1[3-9]\d{9}`)
	}
	if query.Amount {
		patterns = append(patterns, `[\d.,]+\s?(?:万元|亿元)`)
	}
	if len(patterns) == 0 {
		return nil, nil
	}
	pattern := regexp.MustCompile(strings.Join(patterns, "|"))
	var hits []Hit
	for page := range pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := text(ctx, page)
		if err != nil {
			return nil, err
		}
		s := string(p.Runes)
		index, last := 0, 0
		for _, loc := range pattern.FindAllStringIndex(s, -1) {
			start := index + utf8.RuneCountInString(s[last:loc[0]])
			end := start + utf8.RuneCountInString(s[loc[0]:loc[1]])
			index, last = end, loc[1]
			if rects := p.Rects(start, end); len(rects) != 0 {
				hits = append(hits, Hit{Page: page, Start: start, End: end, Rects: rects})
			}
		}
	}
	return hits, ctx.Err()
}
