// Command gen writes the editable document shown in the OnePage Office prototype.
package main

import (
	"context"
	"log"
	"os"
	"time"

	"onepage-office/internal/core/ooxml/docx"
)

func run(text string, size int) *docx.Run {
	return &docx.Run{Text: text, Props: docx.RunProps{SizeHalfPt: size}}
}

func paragraph(text string) *docx.Paragraph {
	return &docx.Paragraph{
		Props: docx.ParaProps{
			Align: "both", IndentFirstTwips: 550, SpacingAfterTwips: 150, Line: 382,
		},
		Inlines: []docx.Inline{run(text, 28)},
	}
}

func heading(text, style string, size, before, after int) *docx.Paragraph {
	r := run(text, size)
	r.Props.Bold = true
	return &docx.Paragraph{
		Props: docx.ParaProps{
			StyleID: style, SpacingBeforeTwips: before, SpacingAfterTwips: after, KeepNext: true, Line: 382,
		},
		Inlines: []docx.Inline{r},
	}
}

func listItem(text string) *docx.Paragraph {
	p := paragraph("•    " + text)
	p.Props.Align = "left"
	p.Props.IndentFirstTwips = 0
	p.Props.IndentLeftTwips = 520
	p.Props.SpacingAfterTwips = 40
	return p
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: gen output.docx")
	}
	d := docx.New()
	d.SetSections([]docx.Section{{
		PageWTwips: 12800, PageHTwips: 18100,
		Margins: [4]int{1280, 1408, 1280, 1408}, HeaderTwips: 650, FooterTwips: 576, Cols: 1,
	}})
	header := run("会员系统需求说明\t版本 1.3 · 内部", 18)
	header.Props.FontASCII, header.Props.FontEastAsia, header.Props.Color = "Arial", "PingFang SC", "9ca3af"
	if err := d.SetHeaderFooter(0, "default", false, []docx.Block{&docx.Paragraph{
		Props:   docx.ParaProps{TabStopsTwips: []int{8760}},
		Inlines: []docx.Inline{header},
	}}); err != nil {
		log.Fatal(err)
	}
	title := heading("会员系统需求说明", "Title", 52, 90, 40)
	title.Props.Align = "center"
	title.Props.SpacingBeforeTwips += 240
	title.Props.LineRule, title.Props.Line = "exact", 780
	subtitle := run("产品部 · 2026 年 12 月 2 日 · 文档编号 PRD-2026-041", 21)
	subtitle.Props.FontASCII, subtitle.Props.FontEastAsia, subtitle.Props.Color = "Arial", "PingFang SC", "6b7280"
	sub := &docx.Paragraph{Props: docx.ParaProps{Align: "center", SpacingAfterTwips: 220, Line: 382}, Inlines: []docx.Inline{subtitle}}
	goal := paragraph("")
	goal.Inlines = []docx.Inline{run("本项目的目标是", 28), run("在 2027 年第一季度上线统一会员系统", 28), run("，打通三个渠道的会员身份、积分和优惠券，并为后续的精准营销提供数据基础。", 28)}
	review := listItem("")
	revisionDate := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.Local)
	review.Inlines = []docx.Inline{run("•    三个渠道的会员身份合并率达到 ", 28),
		&docx.Del{ID: 1, Author: "王磊", Date: revisionDate, Inlines: []docx.Inline{run("95%", 28)}},
		&docx.Ins{ID: 2, Author: "王磊", Date: revisionDate, Inlines: []docx.Inline{run("98%", 28)}}, run(" 以上", 28)}
	page2 := heading("3　功能需求", "Heading1", 34, 400, 150)
	page2.Props.PageBreakBefore = true
	identity := paragraph("")
	identity.Inlines = []docx.Inline{run("系统以手机号作为主键合并会员。手机号相同但姓名不同时，保留最近一次更新的资料，并在后台标记为待人工确认。", 28),
		run("已注销的会员不参与合并", 28), run("，其历史积分按规则清零。", 28)}
	milestone := paragraph("需求评审 12 月 10 日，技术方案评审 12 月 20 日，开发及联调 2027 年 1 月至 2 月，3 月第一周灰度上线")
	milestone.Inlines = append(milestone.Inlines, &docx.Ins{ID: 3, Author: "陈静", Date: revisionDate, Inlines: []docx.Inline{run("，灰度范围先选华东 20 家门店", 28)}}, run("。", 28))
	table := &docx.Table{Grid: []int{2200, 6000, 1800}}
	for i, values := range [][3]string{
		{"角色", "典型场景", "优先级"},
		{"到店顾客", "结账时报手机号，自动累计积分并使用优惠券", "高"},
		{"线上顾客", "在小程序查看全渠道积分和消费记录", "高"},
		{"门店店员", "为顾客补登过去 30 天的小票，处理积分争议", "中"},
	} {
		row := docx.Row{Header: i == 0}
		for _, value := range values {
			r := run(value, 24)
			if row.Header {
				r.Props.Bold = true
				r.Props.FontASCII, r.Props.FontEastAsia = "Arial", "PingFang SC"
			}
			row.Cells = append(row.Cells, docx.TableCell{
				GridSpan: 1, Blocks: []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{r}, Props: docx.ParaProps{Line: 395}}},
			})
		}
		table.Rows = append(table.Rows, row)
	}
	blocks := []docx.Block{
		title, sub, heading("1　背景与目标", "Heading1", 34, 245, 150),
		paragraph("目前门店、小程序和官网三个渠道的会员数据彼此独立，同一位顾客在不同渠道会被当作三个人。这导致积分无法通用，营销活动重复触达，也无法准确统计复购率。"),
		goal, heading("1.1　成功标准", "Heading2", 29, 260, 100), review,
		listItem("积分在任一渠道获得后，10 秒内在其他渠道可用"),
		listItem("上线后三个月内，复购率提升 5 个百分点"),
		heading("2　用户与场景", "Heading1", 34, 460, 150),
		paragraph("主要用户包括到店顾客、线上顾客和门店店员。店员需要在收银时快速识别会员，并能为顾客补登历史消费记录。"), table,
		page2, heading("3.1　会员身份合并", "Heading2", 29, 260, 100), identity,
		heading("3.2　积分规则", "Heading2", 29, 260, 100),
		paragraph("每消费 1 元累计 1 积分，100 积分可抵扣 1 元。积分有效期为获得之日起 24 个月，到期前 30 天通过短信和小程序消息提醒。"),
		heading("4　非功能需求", "Heading1", 34, 400, 150),
		listItem("收银场景下会员识别响应时间不超过 300 毫秒"),
		listItem("系统可用性不低于 99.9%，单点故障不影响门店收银"),
		listItem("会员手机号等个人信息加密存储，后台查看需二次验证"),
		heading("5　里程碑", "Heading1", 34, 400, 150), milestone,
	}
	d.ReplaceBlocks(0, 0, blocks)
	d.AddComment(docx.RangeRef{StartBlock: 4, StartInline: 1, EndBlock: 4, EndInline: 2}, "王磊", "第一季度时间偏紧，建议拆成两期：先合并身份，再打通积分。")
	d.AddComment(docx.RangeRef{StartBlock: 14, StartInline: 1, EndBlock: 14, EndInline: 2}, "陈静", "注销会员的积分清零需要法务确认，涉及消费者权益。")
	for i := range d.Comments {
		d.Comments[i].Date = time.Date(2026, time.December, 3, 12, 0, 0, 0, time.Local)
	}
	if err := d.Save(context.Background(), os.Args[1]); err != nil {
		log.Fatal(err)
	}
}
