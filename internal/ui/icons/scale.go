package icons

import (
	"regexp"
	"strconv"
	"strings"
)

var pathNumber = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[Ee][+-]?\d+)?`)

// ScalePath scales all lengths in SVG path data. It leaves the arc rotation
// and one-byte flags intact, including flags followed immediately by a number.
func ScalePath(d string, k float64) string {
	var out strings.Builder
	var command byte
	var arcArg int
	var previousNumber bool
	for len(d) > 0 {
		ch := d[0]
		switch {
		case ch == 'A' || ch == 'a':
			command, arcArg = ch, 0
		case strings.ContainsRune("MmLlHhVvCcSsQqTtZz", rune(ch)):
			command = ch
		case ch == ' ' || ch == ',' || ch == '\n' || ch == '\r' || ch == '\t':
		default:
			arc := command == 'A' || command == 'a'
			if arc && (arcArg == 3 || arcArg == 4) && (ch == '0' || ch == '1') {
				arcArg++
				out.WriteByte(ch)
				d = d[1:]
				previousNumber = false
				continue
			}
			raw := pathNumber.FindString(d)
			if raw == "" {
				return ""
			}
			scaled := raw
			if !arc || arcArg != 2 {
				n, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					return ""
				}
				scaled = strconv.FormatFloat(n*k, 'g', 15, 64)
			}
			if previousNumber && scaled[0] != '-' && scaled[0] != '+' {
				out.WriteByte(' ')
			}
			out.WriteString(scaled)
			d = d[len(raw):]
			arcArg = (arcArg + 1) % 7
			previousNumber = true
			continue
		}
		out.WriteByte(ch)
		d = d[1:]
		previousNumber = false
	}
	return out.String()
}
