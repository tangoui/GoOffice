package docx

import (
	"strconv"
	"strings"
)

// IndexEntry reads the text argument of an XE field.
func IndexEntry(instruction string) string {
	command, args, ok := strings.Cut(strings.TrimSpace(instruction), " ")
	if !ok || !strings.EqualFold(command, "XE") {
		return ""
	}
	args = strings.TrimSpace(args)
	if args == "" {
		return ""
	}
	if args[0] != '"' {
		return strings.Fields(args)[0]
	}
	quoted, err := strconv.QuotedPrefix(args)
	if err != nil {
		return ""
	}
	value, _ := strconv.Unquote(quoted)
	return strings.TrimSpace(value)
}

// NewIndexEntry creates a hidden XE field for an index term.
func NewIndexEntry(term string) *Field {
	return &Field{Kind: "simple", Instruction: "XE " + strconv.Quote(term)}
}
