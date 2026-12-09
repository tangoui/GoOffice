package ribbon

import "gooffice/internal/core/kind"

var contextual = map[kind.Kind][]Tab{
	kind.DOC: {
		{Name: "图片工具", Items: []Item{
			B("嵌入型", "image", "dimg:wrap:inline", Item{Pressed: "dimg:wrap:inline"}),
			B("四周型", "layout", "dimg:wrap:left", Item{Pressed: "dimg:wrap:left"}),
			B("上下型", "page1", "dimg:wrap:block", Item{Pressed: "dimg:wrap:block"}),
			Sep(),
			S(
				I("左对齐", "al", "dimg:al:left"),
				I("居中", "alc", "dimg:al:center"),
				I("右对齐", "ar", "dimg:al:right"),
			),
			Sep(),
			B("大小", "crop", "", Item{Dropdown: true}),
			B("边框", "border", "dimg:border", Item{Pressed: "dimg:border"}),
			B("裁剪", "crop", "dimg:crop"),
			Sep(),
			B("替换图片", "image", "dimg:replace"),
			B("删除", "trash", "dimg:del"),
		}},
		{Name: "表格工具", Items: []Item{
			GAL([]GalleryItem{
				{Label: "普通", Value: "st-plain", Preview: "<b style='font-size:.7rem'>▦</b>"},
				{Label: "网格", Value: "st-grid", Preview: "<b style='font-size:.7rem'>▦</b>"},
				{Label: "浅色", Value: "st-light", Preview: "<b style='font-size:.7rem;color:#64748b'>▤</b>"},
				{Label: "蓝色", Value: "st-blue", Preview: "<b style='font-size:.7rem;color:#2b6cf0'>▤</b>"},
				{Label: "绿色", Value: "st-green", Preview: "<b style='font-size:.7rem;color:#1f9d55'>▤</b>"},
			}, "dt"),
			Sep(),
			S(
				I("标题行", "check", "dt:hdr", Item{Pressed: "dt:hdr"}),
				I("镶边行", "check", "dt:band", Item{Pressed: "dt:band"}),
			),
			Sep(),
			S(
				I("在上方插入行", "insrow", "dt:above"),
				I("在下方插入行", "insrow", "dt:below"),
			),
			S(
				I("在左侧插入列", "cols", "dt:left"),
				I("在右侧插入列", "cols", "dt:right"),
			),
			B("删除", "delrow", "", Item{Dropdown: true}),
			Sep(),
			B("合并单元格", "merge", "dt:merge"),
			B("拆分单元格", "split", "dt:split"),
			Sep(),
			S(
				I("平均分布各列", "cols", "dt:even"),
				I("根据内容调整", "fit", "dt:fit"),
			),
			B("底纹", "fill", "", Item{Dropdown: true}),
		}},
	},
	kind.PPT: {
		{Name: "绘图工具", Items: []Item{
			B("形状填充", "fill", "p:fill", Item{Dropdown: true}),
			B("形状轮廓", "pen", "p:line", Item{Dropdown: true}),
			B("形状效果", "shape", "", Item{Dropdown: true}),
			Sep(),
			S(
				I("上移一层", "up", "p:z:1"),
				I("下移一层", "down", "p:z:-1"),
			),
			S(
				I("置于顶层", "up", "p:z:top"),
				I("置于底层", "down", "p:z:bottom"),
			),
			B("对齐", "layout", "", Item{Dropdown: true}),
			B("旋转", "rotate", "", Item{Dropdown: true}),
			Sep(),
			B("大小和位置", "crop", "p:size2"),
			B("复制", "dup", "p:dup"),
			B("删除", "trash", "p:del"),
		}},
		{Name: "文本工具", Items: []Item{
			S(
				R(
					SEL("p-font2", 96, []string{"微软雅黑", "黑体", "宋体", "楷体", "Arial"}, "p:font", "字体"),
					SEL("p-size2", 48, []string{"24", "12", "14", "16", "18", "20", "28", "32", "36", "40", "48", "60"}, "p:size", "字号"),
				),
				R(
					T("bold", "加粗", "p:b", Item{Pressed: "p:b"}),
					T("italic", "倾斜", "p:i", Item{Pressed: "p:i"}),
					T("ul", "下划线", "p:u", Item{Pressed: "p:u"}),
					T("fcolor", "字体颜色", "p:color", Item{Dropdown: true}),
				),
			),
			Sep(),
			S(
				R(
					T("al", "左对齐", "p:al:left", Item{Pressed: "p:al:left"}),
					T("alc", "居中", "p:al:center", Item{Pressed: "p:al:center"}),
					T("ar", "右对齐", "p:al:right", Item{Pressed: "p:al:right"}),
				),
				R(
					T("list", "项目符号", "p:list"),
					T("olist", "编号", "p:olist"),
				),
			),
			Sep(),
			B("文本对齐", "al", "", Item{Dropdown: true}),
			B("文字方向", "text", "", Item{Dropdown: true}),
			B("艺术字样式", "text", "", Item{Dropdown: true}),
		}},
	},
}
