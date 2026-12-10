// Command gen writes the editable templates shipped with OnePage Office.
package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/templates"
)

var wordSections = map[string][]string{
	"会议纪要":   {"会议信息|日期、地点、主持人与参会人员", "议题与结论|逐项记录讨论结论及决策依据。", "行动清单|填写负责人、交付物与完成日期。"},
	"工作周报":   {"本周完成|记录目标、实际结果及相关材料。", "风险与支持|列出当前阻碍与需要协调的事项。", "下周计划|明确优先级、负责人和时间。"},
	"个人简历":   {"个人信息|姓名 · 联系方式 · 求职方向", "工作与项目经历|用结果描述承担的职责和贡献。", "教育与技能|填写专业、学位和熟悉的工具。"},
	"求职信":    {"申请岗位|致招聘团队：", "经历与动机|介绍与岗位相关的经历，并说明申请理由。", "联系方式|感谢阅读，期待进一步交流。"},
	"劳动合同":   {"合同双方|填写用人单位与劳动者的信息。", "工作与报酬|约定合同期限、岗位、工作地点及报酬。", "签署|由双方确认适用条款后签字并注明日期。"},
	"房屋租赁合同": {"房屋与当事人|填写房屋地址、面积和双方信息。", "租期与付款|约定租赁期限、租金、押金及付款日。", "交接与签署|列出钥匙、设备、读数和签署信息。"},
	"通知公告":   {"通知事项|简要说明通知的主题、适用范围和背景。", "执行安排|填写时间、地点、办理步骤和联系人。", "落款|发布单位 · 发布日期"},
}

var sheetRows = map[string][][]any{
	"销售报表":    {{"月份", "产品", "数量", "单价", "销售额"}, {"1 月", "示例产品", 24, 120, "=C4*D4"}},
	"年度预算表":   {{"项目", "计划", "实际", "可用余额"}, {"办公设备", 10000, 2600, "=B4-C4"}},
	"收支记账":    {{"日期", "分类", "说明", "收入", "支出", "净额"}, {"1 月 5 日", "交通", "示例记录", 0, 36, "=D4-E4"}},
	"员工考勤表":   {{"姓名", "部门", "应出勤", "实际出勤", "差额"}, {"示例员工", "运营", 22, 21, "=C4-D4"}},
	"项目进度甘特图": {{"任务", "负责人", "第 1 周", "第 2 周", "第 3 周", "第 4 周"}, {"需求确认", "示例负责人", "■", "■", "", ""}, {"交付复核", "", "", "", "■", "■"}},
	"库存管理":    {{"编号", "名称", "期初", "入库", "出库", "结存"}, {"A-001", "示例物料", 40, 10, 6, "=C4+D4-E4"}},
}

var slideSections = map[string][]string{
	"新品发布会": {"发布亮点", "使用场景", "上市安排"},
	"工作汇报":  {"目标与进度", "本期成果", "下一步"},
	"毕业答辩":  {"研究问题", "过程与方法", "结论与展望"},
	"课程课件":  {"学习目标", "课堂讲解", "练习与回顾"},
	"年终总结":  {"年度目标", "关键结果", "明年计划"},
}

func main() {
	for _, tpl := range templates.All() {
		path := filepath.Join("files", tpl.Name+tpl.Extension())
		var err error
		switch tpl.Kind {
		case kind.DOC:
			err = writeWord(tpl, path)
		case kind.XLS:
			err = writeSheet(tpl, path)
		case kind.PPT:
			err = writeSlides(tpl, path)
		}
		if err != nil {
			log.Fatalf("%s: %v", tpl.Name, err)
		}
	}
}

func writeWord(tpl templates.Template, path string) error {
	doc := docx.New()
	if tpl.Category == "空白" {
		return doc.Save(context.Background(), path)
	}
	para := func(value string, size int, bold bool, color string) *docx.Paragraph {
		return &docx.Paragraph{Props: docx.ParaProps{SpacingAfterTwips: 160},
			Inlines: []docx.Inline{&docx.Run{Text: value, Props: docx.RunProps{SizeHalfPt: size, Bold: bold, Color: color}}}}
	}
	blocks := []docx.Block{para(tpl.Name, 52, true, "2B6CF0")}
	for _, section := range wordSections[tpl.Name] {
		title, body, _ := strings.Cut(section, "|")
		blocks = append(blocks, para(title, 32, true, "273653"), para(body, 24, false, "333333"))
	}
	doc.ReplaceBlocks(0, len(doc.Body), blocks)
	return doc.Save(context.Background(), path)
}

func writeSheet(tpl templates.Template, path string) error {
	book := excelize.NewFile()
	defer book.Close()
	if tpl.Category == "空白" {
		return book.SaveAs(path)
	}
	const ws = "Sheet1"
	rows := sheetRows[tpl.Name]
	end, err := excelize.ColumnNumberToName(len(rows[0]))
	if err != nil {
		return err
	}
	title, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 17, Color: "1F9D55"}})
	if err != nil {
		return err
	}
	header, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F9D55"}}})
	if err != nil {
		return err
	}
	for _, err := range []error{
		book.SetCellValue(ws, "A1", tpl.Name),
		book.SetCellStyle(ws, "A1", "A1", title),
		book.SetColWidth(ws, "A", end, 18),
		book.SetCellStyle(ws, "A3", end+"3", header),
	} {
		if err != nil {
			return err
		}
	}
	for r, row := range rows {
		for c, value := range row {
			ref, err := excelize.CoordinatesToCellName(c+1, r+3)
			if err != nil {
				return err
			}
			if formula, ok := value.(string); ok && strings.HasPrefix(formula, "=") {
				err = book.SetCellFormula(ws, ref, formula)
			} else {
				err = book.SetCellValue(ws, ref, value)
			}
			if err != nil {
				return err
			}
		}
	}
	return book.SaveAs(path)
}

func writeSlides(tpl templates.Template, path string) error {
	p := pptx.New()
	if tpl.Category == "空白" {
		return p.Save(context.Background(), path)
	}
	slideText(p.Slides[0], tpl.Name, "E8590C", 4000, 1800000, true)
	slideText(p.Slides[0], "汇报人 · 日期", "4E5969", 2200, 3200000, false)
	for i, section := range slideSections[tpl.Name] {
		slide := p.AddSlide(p.Layouts[4], len(p.Slides))
		slideText(slide, section, "E8590C", 3200, 650000, true)
		slideText(slide, fmt.Sprintf("%d. 在此填写%s的要点与佐证材料", i+1, section), "4E5969", 2200, 2050000, false)
	}
	return p.Save(context.Background(), path)
}

func slideText(slide *pptx.Slide, value, color string, size int, y int64, bold bool) {
	slide.AddShape(&pptx.SpShape{
		Name: value, Geom: "rect",
		Xfrm: dml.Xfrm{OffX: 1000000, OffY: y, ExtCX: 9800000, ExtCY: 1100000},
		Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{
			Text: value, Bold: bold, SizeHundredthPt: size, Color: dml.Color{Kind: "srgbClr", Value: color},
		}}}}},
	})
}
