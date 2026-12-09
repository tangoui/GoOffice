package xmlx

import (
	"bytes"
	"encoding/xml"
)

func xmlSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

// attributeSpellings recovers the original lexical form only when the start
// tag must be rewritten. The decoder has already validated the attribute
// order and quoting.
func attributeSpellings(tag []byte, attrs []xml.Attr) map[xml.Attr][]byte {
	if len(attrs) == 0 || len(tag) == 0 {
		return nil
	}
	i := 1
	for i < len(tag) && !xmlSpace(tag[i]) {
		i++
	}
	out := make(map[xml.Attr][]byte, len(attrs))
	for _, attr := range attrs {
		start := i
		quote := bytes.IndexAny(tag[i:], "\"'")
		if quote < 0 {
			break
		}
		i += quote
		end := bytes.IndexByte(tag[i+1:], tag[i])
		if end < 0 {
			break
		}
		i += end + 2
		out[attr] = tag[start:i]
	}
	return out
}
