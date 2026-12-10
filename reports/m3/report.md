# OnePage Office M3 文字界面验收

分支 `m3/doc`，基点 `dfada74`。本报告核对文字界面的功能、原型并排图、性能和接入范围。

## 本地提交

| 任务 | 提交 | 交付 |
| --- | --- | --- |
| 1 | `da7b73b` | Shaper、段落分行、中文禁则、光标位置、列表编号 |
| 2 | `51c0443` | 分节、分页、表格、图片环绕、页眉页脚、脚注、目录和增量排版 |
| 3 | `60d2023` | DOCX 打开入口、编辑画布、选区、撤销和输入法组字 |
| 4 | `c48b76d` | 文字与段落格式、样式库、格式刷、标尺、字数 |
| 5 | `34f18b7` | 插入对象、表格和图片上下文工具 |
| 6 | `118a9fc` | 修订、批注、查找替换 |
| 7 | `ce1ddc3` | 文档视图、页面设置、保存、打印、转给 AI |
| 8 | 本报告及 `b4b3e59` | 截图对照、性能采样、验收中发现的问题和回归测试 |

## 并排图及逐屏差异

左为 Edge 无头原型，右为 `TANGO_LAUNCH_BACKGROUND=1` 启动的应用，由 tan MCP 抓取。每张图包含两个同尺寸窗口。应用使用可编辑的“会员系统需求说明.docx”，由 `go run ./internal/docview/testdata/gen <文件名>` 生成。图片、脚注和目录使用带对应 OOXML 对象的同名夹具。原型预开四类示例标签，应用打开本次验收的文字文件。列表、说明和对比状态均使用相同的原型正文。应用的原生控件尺寸、字宽和侧栏卡片与原型仍有下表所列的差异。

| 状态 | 1400×900 | 1280×800 | 对照差异 |
| --- | --- | --- | --- |
| 开始与示例文档 | [对照](../../build/m3/parity/home-1400x900.png) | [对照](../../build/m3/parity/home-1280x800.png) | 纸张、页眉线、正文、表格和侧栏已逐项对照。字体量度和行尾换行存在差异。 |
| 插入 | [对照](../../build/m3/parity/insert-1400x900.png) | [对照](../../build/m3/parity/insert-1280x800.png) | 所选图片来自文件，原型的截屏和手机传图尚无接入。图表置灰。 |
| 引用 | [对照](../../build/m3/parity/references-1400x900.png) | [对照](../../build/m3/parity/references-1280x800.png) | 目录和注释入口可用，题注与交叉引用尚未接入。 |
| 审阅 | [对照](../../build/m3/parity/review-1400x900.png) | [对照](../../build/m3/parity/review-1280x800.png) | 修订和批注可操作，比较与拼写检查置灰。 |
| 视图 | [对照](../../build/m3/parity/view-1400x900.png) | [对照](../../build/m3/parity/view-1280x800.png) | 四种视图可打开。功能区与状态栏的实际文字量度略有差异。 |
| 表格工具 | [对照](../../build/m3/parity/table-1400x900.png) | [对照](../../build/m3/parity/table-1280x800.png) | 应用定位到表格后打开上下文栏，滚动位置与原型不同。 |
| 图片环绕 | [对照](../../build/m3/parity/image-1400x900.png) | [对照](../../build/m3/parity/image-1280x800.png) | 两侧均为四周型环绕，样图比例、环绕留白和缩放控制点的尺寸有差异。 |
| 页眉编辑 | [对照](../../build/m3/parity/header-1400x900.png) | [对照](../../build/m3/parity/header-1280x800.png) | 应用双击页眉后使用页内输入框。页码和首页不同保留在功能区对话框。 |
| 脚注 | [对照](../../build/m3/parity/footnote-1400x900.png) | [对照](../../build/m3/parity/footnote-1280x800.png) | 应用按纸张底部范围放置脚注，原型把脚注置于当页内容之后。可点击编号跳转及返回正文。 |
| 目录 | [对照](../../build/m3/parity/toc-1400x900.png) | [对照](../../build/m3/parity/toc-1280x800.png) | 应用根据真实页号生成条目和引导点，条目缩进、标题对齐和卡片高度仍有差异。 |
| 修订标记 | [对照](../../build/m3/parity/markup-1400x900.png) | [对照](../../build/m3/parity/markup-1280x800.png) | 应用显示真实 DOCX 修订，删除线和插入线使用作者色，卡片格式与原型略有差异。 |
| 批注栏 | [对照](../../build/m3/parity/comments-1400x900.png) | [对照](../../build/m3/parity/comments-1280x800.png) | 应用点击卡片定位选区。原型自带一条线程回复，应用显示经典批注。 |
| 查找替换 | [对照](../../build/m3/parity/find-1400x900.png) | [对照](../../build/m3/parity/find-1280x800.png) | 两侧显示非模态右上浮层和匹配高亮。应用加入计划要求的通配符选项，控件宽度不同。 |
| 字体对话框 | [对照](../../build/m3/parity/font-1400x900.png) | [对照](../../build/m3/parity/font-1280x800.png) | Tango 下拉框、输入框和预览区尺寸仍有差异，小型大写、着重号与隐藏文字尚未接入。 |
| 段落对话框 | [对照](../../build/m3/parity/paragraph-1400x900.png) | [对照](../../build/m3/parity/paragraph-1280x800.png) | 应用使用磅输入及倍数、最小值、固定值的 Word 行距规则。原型以字符或行数显示部分单位。 |
| 大纲视图 | [对照](../../build/m3/parity/outline-1400x900.png) | [对照](../../build/m3/parity/outline-1280x800.png) | 应用可调整级别和折叠分支。工具条控件和标题间距仍不同。 |
| 阅读视图 | [对照](../../build/m3/parity/reading-1400x900.png) | [对照](../../build/m3/parity/reading-1280x800.png) | 应用显示布局中的真实纸张和分页。退出控件和页间距略有差异。 |
| 标尺缩进 | [对照](../../build/m3/parity/ruler-1400x900.png) | [对照](../../build/m3/parity/ruler-1280x800.png) | 原型图展示修改后的标记，应用图通过标尺的键盘调整显示真实缩进与数值。按下、移动、松开和提交的路径由 `TestRulerIndentDragUI` 覆盖。 |
| 深色 | [对照](../../build/m3/parity/dark-1400x900.png) | [对照](../../build/m3/parity/dark-1280x800.png) | 纸张保持浅色。选区、可操作控件和批注颜色存在轻微差异。 |
| 打印预览 | [对照](../../build/m3/parity/print-1400x900.png) | [对照](../../build/m3/parity/print-1280x800.png) | 复用 M1 的预览框架，实际打印纸张与预览排版共用绘制路径，打印机由系统选择。 |

窄窗口按 M0 的 1024 宽口径验收。应用把批注栏收起，功能区可横向滚动。保留 900 与 800 两档高度的图。[1024×900](../../build/m3/parity/narrow-1024x900.png) · [1024×800](../../build/m3/parity/narrow-1024x800.png)

## 性能

Apple M4，macOS arm64，Go 1.27.2，CGO 关闭。在独立的 100 页中英混排 DOCX 上测量，文档以段前分页固定为 100 页。首屏上界测量包含打开、完整分页和第一张 1400×900 离屏画面。按键计时从向 Tango 测试驱动投递字符开始，到画面绘制返回。未测量物理键盘、系统输入法和显示器刷新链路。

| 场景 | 样本数 | P50 | P95 | 计划阈值 |
| --- | ---: | ---: | ---: | ---: |
| 打开到第一页正文布局 | 5 | 4.81 ms | 18.04 ms | 1 s |
| 打开及完整排版 100 页 | 5 | 15.60 ms | 33.77 ms | 3 s |
| 打开、完整排版和离屏首画面 | 5 | 27.32 ms | 82.90 ms | 1 s |
| 字符输入到离屏画面 | 50 | 7.50 ms | 8.42 ms | 16 ms |
| 粘贴约十页及增量排版 | 5 | 1.94 ms | 2.51 ms | 200 ms |

`BenchmarkLayoutPara` 固定宽度 Shaper 为 60.7–61.7 μs/op。`BenchmarkLayout100Pages` 为 16.3–17.0 ms/op。量测命令如下。

```sh
ONEPAGE_M3_MEASURE=1 CGO_ENABLED=0 go test ./internal/shell -run '^TestMeasureWordView$' -count=1 -v
CGO_ENABLED=0 go test ./internal/layout -run '^$' -bench 'Benchmark(LayoutPara|Layout100Pages)$' -benchmem -benchtime=500ms -count=2
```

## 字体回退

| 文字 | DOCX 输入 | OnePage Office 优先链 | 平台回退 |
| --- | --- | --- | --- |
| 东亚文字 | `w:rFonts/@w:eastAsia`，空时采用西文字体偏好 | 请求字体 → Songti SC → STSong → SimSun → Noto Serif CJK SC → Noto Serif SC | Tango 按字符查找本机回退字形 |
| 西文文字 | `w:rFonts/@w:ascii` | 请求字体 → Times New Roman → Liberation Serif → Noto Serif | Tango 按字符查找本机回退字形 |

功能区字体框显示请求字体，查不到该家族时加“（已替换）”。字形测量与绘制使用相同的 Tango 字体选项，系统字体实际来源因平台及字符而异。Unicode 分行和字素边界使用 go-text。Tango 在本机 macOS 使用 CoreText，其他平台沿用 Tango 的 go-text 和系统字体路径。

## 给 M4 的排版接口

`51c0443` 可单独取用段落与分页接口。坐标单位为点，正方向向右和向下。页内盒子坐标基于页面，表格单元格内容基于单元格。段落的 `Line.Y`、`Span.X` 和 `CaretRect` 基于段落。文本偏移以 rune 计数。

| 接口 | 用法 |
| --- | --- |
| `Shaper.Shape`，可选 `FontMetrics.Metrics` | 上层提供带字宽及逻辑 cluster 的字形结果。确定性测试可用固定字宽实现。 |
| `LayoutPara(p, width, sh)` | 对输入 `Para` 返回 `ParaBox`。PPT 文本框可直接提供本地宽度、字形度量和 Run。 |
| `ParaBox.HitTest`，`ParaBox.CaretRect` | 在段内坐标与 rune 光标偏移间转换。|
| `LayoutDoc(d, sh, options)` | 返回包含页面、正文、表格、图片、页眉页脚和脚注等的 `DocLayout`。`OnPage` 可选回调在初次分页时发布正文页，全部域在返回时完成更新。 |
| `DocLayout.Relayout(changed)` | 编辑模型后传入受影响的正文块索引。返回需要重绘的零基页索引，包括已移除的页面。 |
| `ListCounter.Next` | 按文档顺序处理编号实例，返回本级可显示的编号文本。 |

## 公共文件改动

| 文件 | 改动 |
| --- | --- |
| `internal/shell/ai.go` | 当前文字标签可用内存中的最新模型运行原有 Markdown 转换器。 |
| `internal/shell/commands.go` | 注册文字命令，将通用保存、撤销、查找和打印分派到当前文档。 |
| `internal/shell/document.go` | 将 DOCX 标签路由至文字画布，采用原型的侧栏宽度。 |
| `internal/shell/filemenu.go` | 接入文字保存、另存为、页面设置、打印和导出。 |
| `internal/shell/flows_test.go` | 最近文件测试使用实际可打开的 DOCX 夹具。 |
| `internal/shell/menubar.go` | 显示文字的表格工具和图片工具上下文选项卡。 |
| `internal/shell/open.go` | 增加文件打开分派、DOCX 保存对话框和文字快捷键。 |
| `internal/shell/pdfprint.go` | 将 M1 打印预览的通用界面抽出供文字复用。 |
| `internal/shell/ribbonview.go` | 触发文字功能区命令及菜单，显示字体、字号和样式库状态。 |
| `internal/shell/shell.go` | 接入文字窗口状态、阅读和打印视图、关闭确认和保存冲突。 |
| `internal/shell/statusbar.go` | 接入真实页数、字数和四种文字视图。 |

OOXML 修改位于 `internal/ooxml/docx`。新增段落与 Run 局部编辑、分节和页眉页脚写回、编号与样式相关部件、脚注尾注、图像关系和文本框映射。扩展了分页符、表头、字体、修订段落标记及批注的读取或写回。核心文件保真测试从 `ext.docx` 打开并编辑一段，在原子保存后验证正文扩展标记及全部其余部件的字节。

## 阶段限制与待复核

- M5 置灰的项目包括 SmartArt、图表、复杂公式编辑、图片裁剪、批注答复和解决、限制编辑、历史版本与文档加密。邮件合并和宏尚无文字按钮入口。
- 原型的形状、题注、交叉引用、比较、拼写检查、水印、背景和页面边框尚未接入。列表和表格工具以常见 OOXML 子集为准。
- 浮动图片的紧密型环绕使用矩形边界。不同列的复杂表格没有共同分割线时，以行框中心分配内容，可能存在边缘裁切。
- 在最终状态显示中，待接受的跨段删除隐藏被删文字。实际合并段落发生于接受修订。原始状态已验证插入和删除交错时的光标位置。更复杂的嵌套修订仍需用真实文档复核。
- 线性公式以文字插入。既有 OMML 用线性形式显示，部分数学结构、嵌套形状和复杂竖排文本框的布局仍与 Word 有差异。保真回归测试覆盖未触及的扩展结构。
- 截图对照存在各表所列的视觉差异。Windows 与 Linux 完成静态检查。系统打印、真实输入法候选窗及前台窗口由主会话复核。

## 检查输出

下方为最终 `scripts/check.sh` 的完整输出。

```text
==> gofmt -l .
==> go vet ./...
==> go test ./...
?   	onepage-office	[no test files]
ok  	onepage-office/internal/appinfo	0.779s
ok  	onepage-office/internal/command	1.338s
ok  	onepage-office/internal/convert/markdown	6.532s
ok  	onepage-office/internal/docview	2.445s
ok  	onepage-office/internal/icons	2.017s
ok  	onepage-office/internal/keys	2.814s
ok  	onepage-office/internal/kind	0.419s
ok  	onepage-office/internal/layout	0.992s
ok  	onepage-office/internal/ooxml	1.637s
?   	onepage-office/internal/ooxml/dml	[no test files]
ok  	onepage-office/internal/ooxml/docx	2.778s
ok  	onepage-office/internal/ooxml/opc	2.797s
ok  	onepage-office/internal/ooxml/pptx	3.074s
ok  	onepage-office/internal/ooxml/xmlx	3.191s
?   	onepage-office/internal/pdf/atomicfile	[no test files]
ok  	onepage-office/internal/pdf/cache	3.146s
ok  	onepage-office/internal/pdf/engine	13.978s
ok  	onepage-office/internal/pdf/ops	48.944s
ok  	onepage-office/internal/pdfview	13.835s
ok  	onepage-office/internal/ribbon	8.012s
ok  	onepage-office/internal/sheet	8.367s
ok  	onepage-office/internal/sheet/formula	8.283s
?   	onepage-office/internal/sheet/internal/address	[no test files]
ok  	onepage-office/internal/shell	16.599s
ok  	onepage-office/internal/store	7.972s
ok  	onepage-office/internal/theme	8.516s
ok  	onepage-office/internal/widget	8.517s
ok  	onepage-office/internal/workspace	5.693s
==> GOOS=windows go vet ./...
==> GOOS=linux go vet ./...
```
