package sheet

import "unicode/utf16"

type biffSegments struct {
	chunks [][]byte
	part   int
	pos    int
}

func (s *biffSegments) byte() (byte, bool) {
	for s.part < len(s.chunks) {
		chunk := s.chunks[s.part]
		if s.pos < len(chunk) {
			value := chunk[s.pos]
			s.pos++
			return value, true
		}
		s.part++
		s.pos = 0
	}
	return 0, false
}

func (s *biffSegments) number(n int) (uint32, bool) {
	var value uint32
	for i := range n {
		b, ok := s.byte()
		if !ok {
			return 0, false
		}
		value |= uint32(b) << (8 * i)
	}
	return value, true
}

func (s *biffSegments) skip(n uint64) bool {
	for n != 0 && s.part < len(s.chunks) {
		avail := uint64(len(s.chunks[s.part]) - s.pos)
		if avail >= n {
			s.pos += int(n)
			return true
		}
		n -= avail
		s.part++
		s.pos = 0
	}
	return n == 0
}

func (s *biffSegments) characters(n int, wide bool) (string, bool) {
	units := make([]uint16, 0, min(n, 8192))
	for len(units) < n {
		if s.part >= len(s.chunks) {
			return "", false
		}
		chunk := s.chunks[s.part]
		if s.pos == len(chunk) {
			s.part++
			s.pos = 0
			if s.part >= len(s.chunks) || len(s.chunks[s.part]) == 0 {
				return "", false
			}
			wide, s.pos = s.chunks[s.part][0]&1 != 0, 1
			continue
		}
		if !wide {
			units = append(units, uint16(chunk[s.pos]))
			s.pos++
			continue
		}
		if s.pos+2 > len(chunk) {
			return "", false
		}
		units = append(units, bu16(chunk[s.pos:]))
		s.pos += 2
	}
	return string(utf16.Decode(units)), true
}

func (s *biffSegments) richString() (string, bool) {
	n, ok := s.number(2)
	if !ok {
		return "", false
	}
	flags, ok := s.byte()
	if !ok {
		return "", false
	}
	var rich, extended uint32
	if flags&8 != 0 {
		if rich, ok = s.number(2); !ok {
			return "", false
		}
	}
	if flags&4 != 0 {
		if extended, ok = s.number(4); !ok {
			return "", false
		}
	}
	value, ok := s.characters(int(n), flags&1 != 0)
	return value, ok && s.skip(uint64(rich)*4+uint64(extended))
}

func biffSST(parts [][]byte) ([]string, error) {
	s := biffSegments{chunks: parts}
	if _, ok := s.number(4); !ok {
		return nil, biffError("truncated SST count")
	}
	n, ok := s.number(4)
	if !ok {
		return nil, biffError("truncated SST unique count")
	}
	var bytes int64
	for _, part := range parts {
		bytes += int64(len(part))
	}
	if int64(n) > (bytes-8)/3 {
		return nil, biffError("impossible SST string count")
	}
	out := make([]string, 0, n)
	for range n {
		value, ok := s.richString()
		if !ok {
			return nil, biffError("truncated SST string")
		}
		out = append(out, value)
	}
	return out, nil
}

func biffShortString(b []byte) (string, bool) {
	if len(b) < 2 {
		return "", false
	}
	segments := biffSegments{chunks: [][]byte{b}, pos: 2}
	return segments.characters(int(b[0]), b[1]&1 != 0)
}
