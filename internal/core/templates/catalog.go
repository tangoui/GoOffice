// Package templates describes the original document templates bundled with OnePage Office.
package templates

import (
	"embed"
	"slices"
	"strings"

	"onepage-office/internal/core/kind"
)

//go:generate go run ./gen

//go:embed files
var files embed.FS

type Template struct {
	Kind           kind.Kind
	Name, Category string
}

var catalog = []Template{
	{kind.DOC, "空白文字文档", "空白"},
	{kind.DOC, "会议纪要", "报告"},
	{kind.DOC, "工作周报", "报告"},
	{kind.DOC, "个人简历", "简历"},
	{kind.DOC, "求职信", "简历"},
	{kind.DOC, "劳动合同", "合同"},
	{kind.DOC, "房屋租赁合同", "合同"},
	{kind.DOC, "通知公告", "公文"},
	{kind.XLS, "空白表格", "空白"},
	{kind.XLS, "销售报表", "报表"},
	{kind.XLS, "年度预算表", "财务"},
	{kind.XLS, "收支记账", "财务"},
	{kind.XLS, "员工考勤表", "人事"},
	{kind.XLS, "项目进度甘特图", "项目"},
	{kind.XLS, "库存管理", "报表"},
	{kind.PPT, "空白演示", "空白"},
	{kind.PPT, "新品发布会", "商务"},
	{kind.PPT, "工作汇报", "商务"},
	{kind.PPT, "毕业答辩", "教育"},
	{kind.PPT, "课程课件", "教育"},
	{kind.PPT, "年终总结", "商务"},
}

func All() []Template { return slices.Clone(catalog) }

func Categories() []string {
	categories := []string{"全部"}
	for _, tpl := range catalog {
		if tpl.Category != "空白" && !slices.Contains(categories, tpl.Category) {
			categories = append(categories, tpl.Category)
		}
	}
	return categories
}

func Filter(k kind.Kind, category, query string) []Template {
	query = strings.TrimSpace(query)
	var out []Template
	for _, tpl := range catalog {
		if (k == kind.Home || k == tpl.Kind) &&
			(category == "全部" || tpl.Category == category || tpl.Category == "空白") &&
			strings.Contains(tpl.Name, query) {
			out = append(out, tpl)
		}
	}
	return out
}

func (t Template) Extension() string {
	switch t.Kind {
	case kind.DOC:
		return ".docx"
	case kind.XLS:
		return ".xlsx"
	case kind.PPT:
		return ".pptx"
	}
	return ""
}

func (t Template) Read() ([]byte, error) {
	return files.ReadFile("files/" + t.Name + t.Extension())
}
