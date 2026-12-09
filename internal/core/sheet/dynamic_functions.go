package sheet

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
)

func arrayFunction(name string, args []arrayValue) arrayValue {
	arg := func(i int) arrayValue {
		if i < len(args) {
			return args[i]
		}
		return scalar(Value{})
	}
	number := func(i int, fallback float64) float64 {
		if v := arg(i).scalar(); v.Kind != Empty {
			if n, ok := arrayNumeric(v); ok {
				return n
			}
			return math.NaN()
		}
		return fallback
	}
	first := arg(0)
	switch name {
	case "ARRAYROW", "HSTACK":
		return stackArrays(args, false)
	case "ARRAY", "VSTACK":
		return stackArrays(args, true)
	case "SEQUENCE":
		rows, cols, start, step := int(number(0, 0)), int(number(1, 1)), number(2, 1), number(3, 1)
		if len(args) < 1 || len(args) > 4 || math.IsNaN(start) || math.IsNaN(step) {
			break
		}
		return makeArray(rows, cols, func(r, c int) Value {
			return Value{Kind: Number, Num: start + step*float64(r*cols+c)}
		})
	case "FILTER":
		if len(args) >= 2 && len(args) <= 3 {
			return filterArray(first, arg(1), arg(2))
		}
	case "SORT":
		order, index := int(number(2, 1)), int(number(1, 1))-1
		byColumn := arrayTruthy(arg(3).scalar())
		keys := first
		if byColumn {
			keys = transposeArray(keys)
		}
		if index < 0 || index >= keys.cols || order != 1 && order != -1 {
			break
		}
		return sortArrays(first, byColumn, []arraySortKey{{keys, index, order}})
	case "SORTBY":
		var keys []arraySortKey
		byColumn := arg(1).rows == 1 && arg(1).cols != 1
		for i := 1; i < len(args); i += 2 {
			order, key := int(number(i+1, 1)), args[i]
			if byColumn {
				key = transposeArray(key)
			}
			if key.cols != 1 || key.rows != first.rows && !byColumn || byColumn && key.rows != first.cols || order != 1 && order != -1 {
				return arrayError("#VALUE!")
			}
			keys = append(keys, arraySortKey{key, 0, order})
		}
		if len(keys) != 0 {
			return sortArrays(first, byColumn, keys)
		}
	case "UNIQUE":
		if len(args) >= 1 && len(args) <= 3 {
			return uniqueArray(first, arrayTruthy(arg(1).scalar()), arrayTruthy(arg(2).scalar()))
		}
	case "XLOOKUP", "XMATCH":
		return lookupArray(name, args, number)
	case "TRANSPOSE":
		if len(args) == 1 {
			return transposeArray(first)
		}
	case "TAKE", "DROP":
		if len(args) >= 2 && len(args) <= 3 {
			rows := int(number(1, float64(first.rows)))
			cols := int(number(2, float64(first.cols)))
			if name == "DROP" && arg(2).scalar().Kind == Empty {
				cols = 0
			}
			r, h := arrayTrim(first.rows, rows, name == "DROP")
			c, w := arrayTrim(first.cols, cols, name == "DROP")
			return makeArray(h, w, func(i, j int) Value { return first.at(r+i, c+j) })
		}
	case "CHOOSECOLS", "CHOOSEROWS":
		if len(args) >= 2 {
			return chooseArray(first, args[1:], name == "CHOOSECOLS")
		}
	case "TOCOL", "TOROW":
		if len(args) >= 1 && len(args) <= 3 {
			ignore := int(number(1, 0))
			if ignore < 0 || ignore > 3 {
				break
			}
			values := first.values
			if arrayTruthy(arg(2).scalar()) {
				values = transposeArray(first).values
			}
			values = slices.DeleteFunc(slices.Clone(values), func(v Value) bool {
				return ignore&1 != 0 && v.Kind == Empty || ignore&2 != 0 && v.Kind == Error
			})
			if name == "TOCOL" {
				return makeArray(len(values), 1, func(r, _ int) Value { return values[r] })
			}
			return makeArray(1, len(values), func(_, c int) Value { return values[c] })
		}
	case "TEXTSPLIT":
		if len(args) >= 2 && len(args) <= 6 {
			return textSplitArray(args, arg)
		}
	case "TEXTBEFORE", "TEXTAFTER":
		if len(args) >= 2 && len(args) <= 6 {
			return splitTextOccurrence(name, arg, int(number(2, 1)))
		}
	case "EXPAND":
		rows, cols := int(number(1, float64(first.rows))), int(number(2, float64(first.cols)))
		if rows < first.rows || cols < first.cols || len(args) < 2 {
			break
		}
		pad := arg(3).scalar()
		if pad.Kind == Empty {
			pad = arrayError("#N/A").scalar()
		}
		return makeArray(rows, cols, func(r, c int) Value {
			if r < first.rows && c < first.cols {
				return first.at(r, c)
			}
			return pad
		})
	case "WRAPROWS", "WRAPCOLS":
		width := int(number(1, 0))
		if width < 1 || width > maxArrayCells || first.rows > 1 && first.cols > 1 {
			break
		}
		width = min(width, len(first.values))
		if width == 0 {
			break
		}
		pad := arg(2).scalar()
		if pad.Kind == Empty {
			pad = arrayError("#N/A").scalar()
		}
		height := (len(first.values) + width - 1) / width
		return makeArray(height, width, func(r, c int) Value {
			i := r*width + c
			if i >= len(first.values) {
				return pad
			}
			return first.values[i]
		}).transposeIf(name == "WRAPCOLS")
	case "SUM", "AVERAGE", "MIN", "MAX", "COUNT", "COUNTA", "PRODUCT":
		return aggregateArray(name, args)
	case "ROWS":
		return arrayNumber(float64(first.rows))
	case "COLUMNS":
		return arrayNumber(float64(first.cols))
	case "INDEX":
		r, c := int(number(1, 0)), int(number(2, 1))
		if r < 0 || r > first.rows || c < 0 || c > first.cols {
			return arrayError("#REF!")
		}
		top, left, rows, cols := max(0, r-1), max(0, c-1), 1, 1
		if r == 0 {
			rows = first.rows
		}
		if c == 0 {
			cols = first.cols
		}
		return makeArray(rows, cols, func(i, j int) Value { return first.at(top+i, left+j) })
	case "IF", "IFERROR", "IFNA":
		second, third := arg(1), arg(2)
		return makeArray(max(first.rows, second.rows, third.rows), max(first.cols, second.cols, third.cols), func(r, c int) Value {
			condition := first.at(r, c)
			if name != "IF" {
				if condition.Kind == Error && (name == "IFERROR" || condition.Str == "#N/A") {
					return second.at(r, c)
				}
				return condition
			}
			if condition.Kind == Error {
				return condition
			}
			if arrayTruthy(condition) {
				return second.at(r, c)
			}
			return third.at(r, c)
		})
	case "ABS", "SQRT", "INT", "ROUND", "UPPER", "LOWER", "LEN":
		return makeArray(first.rows, first.cols, func(r, c int) Value {
			v := first.at(r, c)
			if v.Kind == Error {
				return v
			}
			if name == "UPPER" {
				return Value{Kind: String, Str: strings.ToUpper(valueText(v))}
			}
			if name == "LOWER" {
				return Value{Kind: String, Str: strings.ToLower(valueText(v))}
			}
			if name == "LEN" {
				return Value{Kind: Number, Num: float64(len([]rune(valueText(v))))}
			}
			n, ok := arrayNumeric(v)
			if !ok {
				return Value{Kind: Error, Str: "#VALUE!"}
			}
			switch name {
			case "ABS":
				n = math.Abs(n)
			case "SQRT":
				n = math.Sqrt(n)
			case "INT":
				n = math.Floor(n)
			case "ROUND":
				power := math.Pow(10, number(1, 0))
				n = math.Round(n*power) / power
			}
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return Value{Kind: Error, Str: "#NUM!"}
			}
			return Value{Kind: Number, Num: n}
		})
	default:
		return arrayError("#NAME?")
	}
	return arrayError("#VALUE!")
}

func (a arrayValue) transposeIf(yes bool) arrayValue {
	if yes {
		return transposeArray(a)
	}
	return a
}

func splitTextOccurrence(name string, arg func(int) arrayValue, occurrence int) arrayValue {
	text, delimiter := valueText(arg(0).scalar()), valueText(arg(1).scalar())
	if occurrence == 0 {
		return arrayError("#VALUE!")
	}
	if delimiter == "" {
		if (name == "TEXTBEFORE") == (occurrence > 0) {
			text = ""
		}
		return scalar(Value{Kind: String, Str: text})
	}
	pattern := regexp.QuoteMeta(delimiter)
	if arrayTruthy(arg(3).scalar()) {
		pattern = "(?i)" + pattern
	}
	matches := regexp.MustCompile(pattern).FindAllStringIndex(text, -1)
	matchEnd := arrayTruthy(arg(4).scalar())
	if matchEnd && occurrence > 0 {
		matches = append(matches, []int{len(text), len(text)})
	} else if matchEnd {
		matches = append([][]int{{0, 0}}, matches...)
	}
	index := occurrence - 1
	if occurrence < 0 {
		index = len(matches) + occurrence
	}
	if index < 0 || index >= len(matches) {
		if fallback := arg(5); fallback.scalar().Kind != Empty {
			return fallback
		}
		return arrayError("#N/A")
	}
	if name == "TEXTBEFORE" {
		text = text[:matches[index][0]]
	} else {
		text = text[matches[index][1]:]
	}
	return scalar(Value{Kind: String, Str: text})
}

func transposeArray(a arrayValue) arrayValue {
	return makeArray(a.cols, a.rows, func(r, c int) Value { return a.at(c, r) })
}

func stackArrays(args []arrayValue, vertical bool) arrayValue {
	if len(args) == 0 {
		return arrayError("#VALUE!")
	}
	if !vertical {
		args = slices.Clone(args)
		for i, a := range args {
			args[i] = transposeArray(a)
		}
	}
	rows, cols := 0, 0
	for _, a := range args {
		rows += a.rows
		cols = max(cols, a.cols)
	}
	current, offset := 0, 0
	out := makeArray(rows, cols, func(r, c int) Value {
		for r >= offset+args[current].rows {
			offset += args[current].rows
			current++
		}
		a := args[current]
		if c >= a.cols {
			return Value{Kind: Error, Str: "#N/A"}
		}
		return a.at(r-offset, c)
	})
	if !vertical {
		return transposeArray(out)
	}
	return out
}

func filterArray(data, include, fallback arrayValue) arrayValue {
	byColumn := include.rows == 1 && data.cols == include.cols && include.cols != 1
	if byColumn {
		data, include = transposeArray(data), transposeArray(include)
	}
	if include.cols != 1 || include.rows != data.rows {
		return arrayError("#VALUE!")
	}
	var indexes []int
	for i, value := range include.values {
		if value.Kind == Error {
			return scalar(value)
		}
		if arrayTruthy(value) {
			indexes = append(indexes, i)
		}
	}
	if len(indexes) == 0 {
		if fallback.scalar().Kind == Empty {
			return arrayError("#CALC!")
		}
		return fallback
	}
	return selectArrayRows(data, indexes, byColumn)
}

type arraySortKey struct {
	array  arrayValue
	column int
	order  int
}

func sortArrays(data arrayValue, byColumn bool, keys []arraySortKey) arrayValue {
	if byColumn {
		data = transposeArray(data)
	}
	indexes := make([]int, data.rows)
	for i := range indexes {
		indexes[i] = i
	}
	slices.SortStableFunc(indexes, func(i, j int) int {
		for _, key := range keys {
			a, b := key.array.at(i, key.column), key.array.at(j, key.column)
			if a.Kind == Empty || b.Kind == Empty {
				if n := cmp.Compare(int(a.Kind), int(b.Kind)); n != 0 {
					return -n
				}
				continue
			}
			if n := compareValues(a, b); n != 0 {
				return key.order * n
			}
		}
		return 0
	})
	return selectArrayRows(data, indexes, byColumn)
}

func selectArrayRows(data arrayValue, indices []int, transpose bool) arrayValue {
	out := makeArray(len(indices), data.cols, func(r, c int) Value { return data.at(indices[r], c) })
	if transpose {
		return transposeArray(out)
	}
	return out
}

func uniqueArray(data arrayValue, byColumn, exactlyOnce bool) arrayValue {
	if byColumn {
		data = transposeArray(data)
	}
	keys := make([]string, data.rows)
	counts := make(map[string]int)
	for r := range data.rows {
		var key strings.Builder
		for c := range data.cols {
			value := comparisonKey(data.at(r, c))
			text := valueText(value)
			key.WriteByte(byte(value.Kind))
			key.WriteString(strings.ReplaceAll(text, "\x00", "\x00\x01"))
			key.WriteString("\x00\x00")
		}
		keys[r] = key.String()
		counts[keys[r]]++
	}
	var indices []int
	for i, key := range keys {
		if count := counts[key]; count > 0 && (!exactlyOnce || count == 1) {
			indices = append(indices, i)
			delete(counts, key)
		}
	}
	return selectArrayRows(data, indices, byColumn)
}

func lookupArray(name string, args []arrayValue, number func(int, float64) float64) arrayValue {
	if len(args) < 2 || name == "XLOOKUP" && len(args) < 3 {
		return arrayError("#VALUE!")
	}
	lookup, keys := args[0].scalar(), args[1]
	if keys.rows > 1 && keys.cols > 1 {
		return arrayError("#VALUE!")
	}
	modeIndex := 2
	if name == "XLOOKUP" {
		modeIndex = 4
	}
	match, search := int(number(modeIndex, 0)), int(number(modeIndex+1, 1))
	if match < -1 || match > 2 || search == 0 || search < -2 || search > 2 {
		return arrayError("#VALUE!")
	}
	var wildcard *regexp.Regexp
	if match == 2 {
		var pattern strings.Builder
		pattern.WriteString("(?is)^")
		runes := []rune(valueText(lookup))
		for i := 0; i < len(runes); i++ {
			switch runes[i] {
			case '*':
				pattern.WriteString(".*")
			case '?':
				pattern.WriteByte('.')
			default:
				if runes[i] == '~' && i+1 < len(runes) {
					i++
				}
				pattern.WriteString(regexp.QuoteMeta(string(runes[i])))
			}
		}
		pattern.WriteByte('$')
		wildcard = regexp.MustCompile(pattern.String())
	}
	index := -1
	for offset := range keys.values {
		i := offset
		if search < 0 {
			i = len(keys.values) - offset - 1
		}
		value := keys.values[i]
		cmp := compareValues(value, lookup)
		if match != 2 && cmp == 0 || wildcard != nil && wildcard.MatchString(valueText(value)) {
			index = i
			break
		}
		if match == -1 && cmp < 0 && (index < 0 || compareValues(value, keys.values[index]) > 0) ||
			match == 1 && cmp > 0 && (index < 0 || compareValues(value, keys.values[index]) < 0) {
			index = i
		}
	}
	if index < 0 {
		if name == "XLOOKUP" && len(args) > 3 && args[3].scalar().Kind != Empty {
			return args[3]
		}
		return arrayError("#N/A")
	}
	if name == "XMATCH" {
		return arrayNumber(float64(index + 1))
	}
	data := args[2]
	if keys.cols == 1 && keys.rows == data.rows {
		return selectArrayRows(data, []int{index}, false)
	}
	if keys.rows == 1 && keys.cols == data.cols {
		return selectArrayRows(transposeArray(data), []int{index}, true)
	}
	return arrayError("#VALUE!")
}

func arrayTrim(size, count int, drop bool) (start, length int) {
	if count < 0 {
		length = min(size, -max(count, -size))
		if drop {
			return 0, size - length
		}
		return size - length, length
	}
	length = min(count, size)
	if drop {
		return length, size - length
	}
	return 0, length
}

func chooseArray(data arrayValue, args []arrayValue, columns bool) arrayValue {
	if columns {
		data = transposeArray(data)
	}
	var indices []int
	for _, arg := range args {
		for _, value := range arg.values {
			n, ok := arrayNumeric(value)
			i := int(n)
			if !ok || i == 0 || i < -data.rows || i > data.rows {
				return arrayError("#VALUE!")
			}
			if i < 0 {
				i += data.rows + 1
			}
			indices = append(indices, i-1)
		}
	}
	return selectArrayRows(data, indices, columns)
}

func textSplitArray(args []arrayValue, arg func(int) arrayValue) arrayValue {
	text, colDelimiter, rowDelimiter := valueText(args[0].scalar()), valueText(args[1].scalar()), valueText(arg(2).scalar())
	if colDelimiter == "" && rowDelimiter == "" {
		return arrayError("#VALUE!")
	}
	split := func(text, delimiter string) []string {
		if delimiter == "" {
			return []string{text}
		}
		if arrayTruthy(arg(4).scalar()) {
			return regexp.MustCompile("(?i)"+regexp.QuoteMeta(delimiter)).Split(text, -1)
		}
		return strings.Split(text, delimiter)
	}
	var rows [][]string
	width := 0
	for _, row := range split(text, rowDelimiter) {
		if row == "" && arrayTruthy(arg(3).scalar()) {
			continue
		}
		fields := split(row, colDelimiter)
		if arrayTruthy(arg(3).scalar()) {
			fields = slices.DeleteFunc(fields, func(s string) bool { return s == "" })
		}
		width = max(width, len(fields))
		rows = append(rows, fields)
	}
	pad := arg(5).scalar()
	if pad.Kind == Empty {
		pad = Value{Kind: Error, Str: "#N/A"}
	}
	return makeArray(len(rows), width, func(r, c int) Value {
		if c >= len(rows[r]) {
			return pad
		}
		return Value{Kind: String, Str: rows[r][c]}
	})
}

func aggregateArray(name string, args []arrayValue) arrayValue {
	sum, product, minimum, maximum, count, nonEmpty := 0.0, 1.0, math.Inf(1), math.Inf(-1), 0, 0
	for _, arg := range args {
		for _, v := range arg.values {
			if v.Kind != Empty {
				nonEmpty++
			}
			if v.Kind == Error && name != "COUNT" && name != "COUNTA" {
				return scalar(v)
			}
			if v.Kind == Number {
				sum += v.Num
				product *= v.Num
				minimum, maximum = min(minimum, v.Num), max(maximum, v.Num)
				count++
			}
		}
	}
	switch name {
	case "COUNT":
		return arrayNumber(float64(count))
	case "COUNTA":
		return arrayNumber(float64(nonEmpty))
	case "AVERAGE":
		if count == 0 {
			return arrayError("#DIV/0!")
		}
		return arrayNumber(sum / float64(count))
	case "PRODUCT", "MIN", "MAX":
		if count == 0 {
			return arrayNumber(0)
		}
		return arrayNumber(map[string]float64{"PRODUCT": product, "MIN": minimum, "MAX": maximum}[name])
	default:
		return arrayNumber(sum)
	}
}
