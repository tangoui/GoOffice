package shell

import (
	"math"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

type ribbonFormulaExample struct {
	args string
	num  float64
	text string
	kind sheet.ValueKind
}

func xlsSemanticFormulas() []ribbonSemanticCase {
	number := func(args string, answer float64) ribbonFormulaExample {
		return ribbonFormulaExample{args: args, num: answer, kind: sheet.Number}
	}
	str := func(args, answer string) ribbonFormulaExample {
		return ribbonFormulaExample{args: args, text: answer, kind: sheet.String}
	}
	boolean := func(args string, answer bool) ribbonFormulaExample {
		var value float64
		if answer {
			value = 1
		}
		return ribbonFormulaExample{args: args, num: value, kind: sheet.Bool}
	}
	examples := map[string]ribbonFormulaExample{
		"SUM": number("2,3", 5), "AVERAGE": number("2,4", 3), "COUNT": number(`1,"x",2`, 2), "MAX": number("1,8,2", 8), "MIN": number("1,8,2", 1),
		"PMT": number("0,2,100", -50), "FV": number("0,2,-25,0", 50), "PV": number("0,2,-25", 50),
		"NPV": number("0,500,1000", 1500), "IRR": number("{-1000;1100}", .1),
		"IF": str(`2>1,"ok","bad"`, "ok"), "IFERROR": number("1/0,42", 42),
		"AND": boolean("TRUE,FALSE", false), "OR": boolean("FALSE,TRUE", true), "NOT": boolean("TRUE", false),
		"LEN": number(`"xyz"`, 3), "LEFT": str(`"abcd",2`, "ab"), "RIGHT": str(`"abcd",2`, "cd"),
		"MID": str(`"abcde",2,3`, "bcd"), "CONCAT": str(`"ab","cd"`, "abcd"),
		"UPPER": str(`"abc"`, "ABC"), "LOWER": str(`"ABC"`, "abc"), "TRIM": str(`"  a   b  "`, "a b"),
		"YEAR": number("45292", 2024), "MONTH": number("45323", 2),
		"VLOOKUP": number(`"Pear",A2:B4,2,FALSE`, 5), "XLOOKUP": number(`"Pear",A2:A4,B2:B4`, 5),
		"ROUND": number("1.254,2", 1.25), "ROUNDUP": number("1.251,2", 1.26), "ROUNDDOWN": number("1.259,2", 1.25),
		"SUMIF": number(`B2:B4,">5"`, 18), "ABS": number("-17", 17), "INT": number("-1.9", -2),
		"MOD": number("17,5", 2), "SQRT": number("81", 9), "POWER": number("2,3", 8), "PRODUCT": number("3,4,5", 60),
		"COUNTIF": number(`B2:B4,">5"`, 2), "COUNTIFS": number(`B2:B4,">5",B2:B4,"<10"`, 2),
		"AVERAGEIF": number(`B2:B4,">5"`, 9), "AVERAGEIFS": number(`B2:B4,B2:B4,">5"`, 9),
		"COUNTA": number("A2:A4", 3), "RANK": number("B3,B2:B4,0", 3), "MEDIAN": number("1,8,2", 2),
		"STDEV": number("1,3,5", 2), "VAR": number("1,3,5", 4),
		"CONVERT": number(`1,"m","cm"`, 100), "DEC2BIN": str("10", "1010"), "DEC2HEX": str("31", "1F"),
		"BIN2DEC": number(`"1010"`, 10), "HEX2DEC": number(`"1F"`, 31), "COMPLEX": str("3,4", "3+4i"),
		"IMREAL": number(`"3+4i"`, 3), "IMAGINARY": number(`"3+4i"`, 4),
		"ISNUMBER": boolean("42", true), "ISTEXT": boolean(`"text"`, true), "ISBLANK": boolean("F2", true),
		"ISERROR": boolean("1/0", true), "ISNA": boolean("NA()", true), "ISLOGICAL": boolean("FALSE", true),
		"TYPE": number(`"x"`, 2), "N": number("TRUE", 1), "NA": {text: "#N/A", kind: sheet.Error},
	}
	var cases []ribbonSemanticCase
	for _, group := range []struct{ button, parent, functions string }{
		{"常用函数", "", "SUM AVERAGE COUNT MAX MIN"},
		{"财务", "", "PMT FV PV NPV IRR"},
		{"逻辑", "", "IF IFERROR AND OR NOT"},
		{"文本", "", "LEN LEFT RIGHT MID CONCAT UPPER LOWER TRIM"},
		{"日期时间", "", "YEAR MONTH"},
		{"查找引用", "", "VLOOKUP XLOOKUP"},
		{"数学", "", "ROUND ROUNDUP ROUNDDOWN SUMIF ABS INT MOD SQRT POWER PRODUCT"},
		{"统计", "", "COUNTIF AVERAGEIF COUNTA RANK"},
		{"其他函数", "统计", "COUNTIF COUNTIFS AVERAGEIF AVERAGEIFS COUNTA RANK MEDIAN STDEV VAR"},
		{"其他函数", "工程", "CONVERT DEC2BIN DEC2HEX BIN2DEC HEX2DEC COMPLEX IMREAL IMAGINARY"},
		{"其他函数", "信息", "ISNUMBER ISTEXT ISBLANK ISERROR ISNA ISLOGICAL TYPE N NA"},
	} {
		for _, name := range strings.Fields(group.functions) {
			path := []string{name}
			if group.parent != "" {
				path = []string{group.parent, name}
			}
			cases = append(cases, xlsSemanticFormulaCase(semanticCase("formulas", group.button, path...), name, examples[name], false))
		}
		tc := semanticCase("formulas", group.button, "插入函数…")
		if group.parent != "" {
			tc = semanticCase("formulas", group.button, group.parent, "插入函数")
		}
		cases = append(cases, xlsSemanticFormulaCase(tc, "SUM", examples["SUM"], true))
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("formulas", "插入函数"),
		semanticCase("formulas", "最近使用", "插入函数"),
		semanticCase("formulas", "自动求和", "其他函数…"),
		semanticCase("home", "求和", "其他函数…"),
	} {
		cases = append(cases, xlsSemanticFormulaCase(tc, "SUM", examples["SUM"], true))
	}
	return cases
}

func xlsSemanticFormulaCase(tc ribbonSemanticCase, name string, example ribbonFormulaExample, picker bool) ribbonSemanticCase {
	tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2") }
	tc.fill = func(t *testing.T, d *ui.Driver) {
		if picker {
			semanticType(t, d, i18n.T("sheet.edit.searchForAFunction"), name)
		}
	}
	tc.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if picker {
			label := "取消"
			if apply {
				label = "确定"
			}
			semanticDialogButton(t, d, label)
			if !apply {
				return
			}
		}
		d.Settle()
		d.Type(example.args + ")")
		if !apply {
			d.Key(input.KeyEscape, 0)
			return
		}
		d.Key(input.KeyEnter, 0)
	}
	tc.check = func(t *testing.T, m ribbonSemanticModel) {
		cell := m.book.ActiveSheet().Cell(1, 4)
		semanticEqual(t, "stored formula", cell.Formula, name+"("+example.args+")")
		semanticEqual(t, "value type", cell.Value.Kind, example.kind)
		switch example.kind {
		case sheet.Number:
			if math.Abs(cell.Value.Num-example.num) > 1e-8 {
				t.Errorf("value = %v, want %v", cell.Value.Num, example.num)
			}
		case sheet.Bool:
			semanticEqual(t, "boolean", cell.Value.Bool, example.num == 1)
		default:
			semanticEqual(t, "value", cell.Value.Str, example.text)
		}
	}
	return tc
}
