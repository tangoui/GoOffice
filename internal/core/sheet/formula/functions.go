package formula

import "slices"

type FuncInfo struct {
	Name, Category, Signature, Desc string
}

// Functions returns the functions offered by the formula picker.
func Functions() []FuncInfo { return slices.Clone(functions) }

var functions = []FuncInfo{
	{"SUM", "palette.common", "数值1, [数值2], …", "返回所有参数之和"},
	{"AVERAGE", "palette.common", "数值1, [数值2], …", "返回参数的平均值"},
	{"IF", "ribbon.toolbar.logical", "测试条件, 真值, [假值]", "条件成立返回真值，否则返回假值"},
	{"COUNT", "palette.common", "值1, [值2], …", "计算包含数字的单元格个数"},
	{"MAX", "palette.common", "数值1, [数值2], …", "返回最大值"},
	{"MIN", "palette.common", "数值1, [数值2], …", "返回最小值"},
	{"ROUND", "sheet.edit.math", "数值, 小数位数", "按指定位数四舍五入"},
	{"ROUNDUP", "sheet.edit.math", "数值, 小数位数", "向上舍入"},
	{"ROUNDDOWN", "sheet.edit.math", "数值, 小数位数", "向下舍入"},
	{"SUMIF", "sheet.edit.math", "区域, 条件, [求和区域]", "对满足条件的单元格求和"},
	{"COUNTIF", "sheet.edit.statistical", "区域, 条件", "计算满足条件的单元格个数"},
	{"AVERAGEIF", "sheet.edit.statistical", "区域, 条件, [求平均区域]", "对满足条件的单元格求平均"},
	{"COUNTA", "sheet.edit.statistical", "值1, [值2], …", "计算非空单元格个数"},
	{"VLOOKUP", "ribbon.toolbar.lookupReference", "查找值, 数据表, 列序数, [匹配条件]", "在表格首列查找，返回同一行指定列的值"},
	{"IFERROR", "ribbon.toolbar.logical", "值, 错误值", "公式出错时返回指定值"},
	{"AND", "ribbon.toolbar.logical", "逻辑值1, [逻辑值2], …", "所有条件都成立时返回 TRUE"},
	{"OR", "ribbon.toolbar.logical", "逻辑值1, [逻辑值2], …", "任一条件成立时返回 TRUE"},
	{"NOT", "ribbon.toolbar.logical", "逻辑值", "对逻辑值取反"},
	{"ABS", "sheet.edit.math", "数值", "返回绝对值"},
	{"INT", "sheet.edit.math", "数值", "向下取整"},
	{"MOD", "sheet.edit.math", "数值, 除数", "返回两数相除的余数"},
	{"SQRT", "sheet.edit.math", "数值", "返回平方根"},
	{"POWER", "sheet.edit.math", "数值, 幂", "返回乘幂"},
	{"PRODUCT", "sheet.edit.math", "数值1, [数值2], …", "返回所有参数的乘积"},
	{"RANK", "sheet.edit.statistical", "数值, 引用, [排位方式]", "返回数值在一组数中的排名"},
	{"LEN", "ribbon.toolbar.text", "字符串", "返回文字的字符个数"},
	{"LEFT", "ribbon.toolbar.text", "字符串, [字符个数]", "从左边取若干个字符"},
	{"RIGHT", "ribbon.toolbar.text", "字符串, [字符个数]", "从右边取若干个字符"},
	{"MID", "ribbon.toolbar.text", "字符串, 开始位置, 字符个数", "从中间取若干个字符"},
	{"CONCAT", "ribbon.toolbar.text", "字符串1, [字符串2], …", "把多段文字连起来"},
	{"UPPER", "ribbon.toolbar.text", "字符串", "转成大写"},
	{"LOWER", "ribbon.toolbar.text", "字符串", "转成小写"},
	{"TRIM", "ribbon.toolbar.text", "字符串", "去掉多余空格"},
	{"TODAY", "ribbon.toolbar.dateTime", "", "返回今天的日期"},
	{"NOW", "ribbon.toolbar.dateTime", "", "返回当前日期和时间"},
	{"YEAR", "ribbon.toolbar.dateTime", "日期", "返回年份"},
	{"MONTH", "ribbon.toolbar.dateTime", "日期", "返回月份"},
	{"XLOOKUP", "ribbon.toolbar.lookupReference", "lookup_value, lookup_array, return_array, [if_not_found], [match_mode], [search_mode]", ""},
	{"PMT", "ribbon.toolbar.financial", "rate, nper, pv, [fv], [type]", ""},
	{"FV", "ribbon.toolbar.financial", "rate, nper, pmt, [pv], [type]", ""},
	{"PV", "ribbon.toolbar.financial", "rate, nper, pmt, [fv], [type]", ""},
	{"NPV", "ribbon.toolbar.financial", "rate, value1, [value2], …", ""},
	{"IRR", "ribbon.toolbar.financial", "values, [guess]", ""},
}
