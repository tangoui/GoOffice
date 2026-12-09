package legacydoc

import "fmt"

func (w *wordExport) fkps(main *[]byte, runs []exportRun, paragraph bool) ([]byte, error) {
	if len(runs) == 0 {
		return nil, nil
	}
	*main = append(*main, make([]byte, (512-len(*main)%512)%512)...)
	var starts, pages []byte
	for first := 0; first < len(runs); {
		if err := w.ctx.Err(); err != nil {
			return nil, err
		}
		var page [512]byte
		var offsets [101]byte
		next := first
		bottom := 510
		stride := 1
		if paragraph {
			stride = 13
		}
		for next < len(runs) && next-first < len(offsets) {
			run := runs[next]
			props := run.props
			if paragraph && len(props) > 240 {
				if len(props) > 65535 {
					return nil, fmt.Errorf("段落格式超过 .doc 容量")
				}
				offset := uint32(len(w.data))
				contents := props[2:]
				if style := u16(props); style != 0 {
					contents = append(prop16(nil, 0x4600, int(style)), contents...)
				}
				w.data = order.AppendUint16(w.data, uint16(len(contents)))
				w.data = append(w.data, contents...)
				props = prop32([]byte{0, 0}, 0x6646, offset)
				runs[next].props = props
			}
			count := next - first + 1
			cursor := bottom
			if len(props) != 0 {
				header := 1
				if paragraph {
					header = 2
				}
				cursor = (bottom - header - len(props)) &^ 1
			}
			if cursor < 4*(count+1)+stride*count {
				break
			}
			if len(props) != 0 {
				offsets[count-1] = byte(cursor / 2)
				if paragraph {
					// Use the extended even-length PAPX form.
					page[cursor+1] = byte((len(props) + 1) / 2)
					copy(page[cursor+2:], props)
				} else {
					page[cursor] = byte(len(props))
					copy(page[cursor+1:], props)
				}
			}
			bottom = cursor
			next++
		}
		if next == first {
			return nil, fmt.Errorf("段落或字符格式超过 .doc 容量")
		}
		count := next - first
		positions := (count + 1) * 4
		for i := range count {
			order.PutUint32(page[i*4:], uint32(runs[first+i].start))
			page[positions+i*stride] = offsets[i]
		}
		order.PutUint32(page[count*4:], uint32(runs[next-1].end))
		page[511] = byte(count)
		starts = order.AppendUint32(starts, uint32(runs[first].start))
		pages = order.AppendUint32(pages, uint32(len(*main)/512))
		*main = append(*main, page[:]...)
		first = next
	}
	starts = order.AppendUint32(starts, uint32(runs[len(runs)-1].end))
	return append(starts, pages...), nil
}
