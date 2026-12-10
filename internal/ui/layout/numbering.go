package layout

import (
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/docx"
)

// ListCounter expands numbering markers in document order. Separate numId
// instances maintain independent counters.
type ListCounter struct {
	counts map[int][9]int
	seen   map[int][9]bool
}

func (c *ListCounter) Next(n *docx.Numbering, numID, level int) string {
	if n == nil || numID <= 0 || level < 0 || level >= 9 {
		return ""
	}
	style := n.Level(numID, level)
	if style.Text == "" || style.Format == "none" {
		return ""
	}
	if c.counts == nil {
		c.counts = make(map[int][9]int)
		c.seen = make(map[int][9]bool)
	}
	counts, seen := c.counts[numID], c.seen[numID]
	for i := 0; i <= level; i++ {
		if !seen[i] {
			counts[i] = n.Level(numID, i).Start
			seen[i] = true
		} else if i == level {
			counts[i]++
		}
	}
	clear(seen[level+1:])
	c.counts[numID], c.seen[numID] = counts, seen

	var label strings.Builder
	for i := 0; i < len(style.Text); i++ {
		if style.Text[i] == '%' && i+1 < len(style.Text) && style.Text[i+1] >= '1' && style.Text[i+1] <= '9' {
			i++
			referenced := int(style.Text[i] - '1')
			if referenced <= level {
				label.WriteString(formatNumber(counts[referenced], n.Level(numID, referenced).Format))
			}
			continue
		}
		label.WriteByte(style.Text[i])
	}
	return label.String()
}

func formatNumber(n int, format string) string {
	switch format {
	case "lowerLetter", "upperLetter":
		if n > 0 {
			base := 'a'
			if format == "upperLetter" {
				base = 'A'
			}
			// Word's alphabetic numbering repeats the same letter after Z.
			return strings.Repeat(string(base+rune((n-1)%26)), min(1024, (n-1)/26+1))
		}
	case "lowerRoman", "upperRoman":
		if n > 0 && n < 4000 {
			var result strings.Builder
			for _, token := range []struct {
				value int
				text  string
			}{
				{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"},
				{40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"},
			} {
				result.WriteString(strings.Repeat(token.text, n/token.value))
				n %= token.value
			}
			if format == "lowerRoman" {
				return strings.ToLower(result.String())
			}
			return result.String()
		}
	case "chineseCounting", "chineseCountingThousand", "ideographDigital":
		if n >= 0 && n < 10000 {
			return chineseNumber(n, format == "ideographDigital")
		}
	case "decimalZero":
		if n >= 0 && n < 10 {
			return "0" + strconv.Itoa(n)
		}
	}
	return strconv.Itoa(n)
}

func chineseNumber(n int, digital bool) string {
	digits := []rune("〇一二三四五六七八九")
	if digital {
		var result strings.Builder
		for _, digit := range strconv.Itoa(n) {
			result.WriteRune(digits[digit-'0'])
		}
		return result.String()
	}
	if n == 0 {
		return "零"
	}
	var result strings.Builder
	zero := false
	for i, place := range []int{1000, 100, 10, 1} {
		digit := n / place
		n %= place
		if digit == 0 {
			zero = result.Len() > 0
			continue
		}
		if zero {
			result.WriteRune('零')
			zero = false
		}
		if digit != 1 || place != 10 || result.Len() != 0 {
			result.WriteRune(digits[digit])
		}
		result.WriteString([]string{"千", "百", "十", ""}[i])
	}
	return result.String()
}
