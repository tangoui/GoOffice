# OnePage Office M4 演示界面验收

分支 `m4/ppt`，基点 `ffd7bc1`。功能覆盖 PPTX 打开、编辑、保存、放映、讲义打印和转给 AI。此处记录本地验收结果，主会话安排真实窗口复核。

## 本地提交

| 任务 | 提交 | 交付 |
| --- | --- | --- |
| 1 | `702314d` | 单页绘制、排版、主题与缩略图 |
| 2 | `55fb124` | 选择、旋转缩放、组合、参考线和撤销 |
| 3 | `96e75ea` | 舞台、缩略图、备注与文本框编辑 |
| 4 | `36d73d4` | 插入、设计和上下文功能区 |
| 5 | `c9979da` | 动画、切换、放映和演讲者视图 |
| 6 | `7c49741` | 浏览、阅读、备注页、保存、打印和转给 AI |
| 7 | `d5f56c3` 及本报告 | 截图复验、跨页撤销与粘贴、输入法焦点及动画保存回归 |

## 截图对照

左侧为同尺寸 Edge 无头原型，右侧为 OnePage Office。窗口画面由后台启动的应用通过 tan MCP 抓取。旋转、参考线、图片工具、表格工具、放映与演讲者视图使用 Tango 离屏绘制。参考线画面保持拖动中的指针状态。版式、主题、首屏和放映画面均使用可编辑的五页“新品发布会.pptx”。最终并排图位于当前工作区的 `build/m4/parity/`。 [新品发布会.pptx](../../build/m4/新品发布会.pptx) · [夹具生成器](../../internal/slidepaint/testdata/sample.py)

| 状态 | 1400×900 | 1280×800 | 对照差异 |
| --- | --- | --- | --- |
| 开始和首屏 | [对照](../../build/m4/parity/home-1400x900.png) | [对照](../../build/m4/parity/home-1280x800.png) | 舞台、备注底色和缩略图描边已对齐。原型预开四类标签，应用为本次验收打开一份演示。标题字宽和阴影量度仍有少量差异。 |
| 插入 | [对照](../../build/m4/parity/insert-1400x900.png) | [对照](../../build/m4/parity/insert-1280x800.png) | 图表编辑、音频和视频按 M5 范围置灰。图片读取系统文件选择器。 |
| 旋转对象 | [对照](../../build/m4/parity/rotated-1400x900.png) | [对照](../../build/m4/parity/rotated-1280x800.png) | 均显示 30° 旋转、八个控制点和旋转柄。原型在直接改角度的验收状态里保留旧缩略图，应用重绘缩略图。 |
| 智能参考线 | [对照](../../build/m4/parity/guides-1400x900.png) | [对照](../../build/m4/parity/guides-1280x800.png) | 两侧显示红色横纵中线。应用画面来自实际吸附，吸附时的标题框位置有差异。 |
| 文本编辑 | [对照](../../build/m4/parity/text-1400x900.png) | [对照](../../build/m4/parity/text-1280x800.png) | 两侧均显示页内编辑。应用选区使用 Tango 光标，光标位置由点下的位置决定。 |
| 形状库 | [对照](../../build/m4/parity/shapes-1400x900.png) | [对照](../../build/m4/parity/shapes-1280x800.png) | 分组、行列和图标尺寸按原型。预览采用同一套 DrawingML 几何，部分轮廓与原型 SVG 的比例有差异。 |
| 设计主题库 | [对照](../../build/m4/parity/design-1400x900.png) | [对照](../../build/m4/parity/design-1280x800.png) | 色卡对齐四种主题。应用对主题色引用按文档主题重绘，并保留用户指定的直接颜色。 |
| 版式库 | [对照](../../build/m4/parity/layouts-1400x900.png) | [对照](../../build/m4/parity/layouts-1280x800.png) | 六张样例卡的占位框来自 PPTX 版式。应用的预览边线和标题卡底色略有差异。 |
| 动画及窗格 | [对照](../../build/m4/parity/animation-1400x900.png) | [对照](../../build/m4/parity/animation-1280x800.png) | 窗格宽度、对象编号和时长条已对照。关闭按钮与触发控件使用 Tango，控件量度略有差异。 |
| 切换 | [对照](../../build/m4/parity/transition-1400x900.png) | [对照](../../build/m4/parity/transition-1280x800.png) | 预览和应用到全部修改真实切换。切换声音置灰。 |
| 浏览视图 | [对照](../../build/m4/parity/sorter-1400x900.png) | [对照](../../build/m4/parity/sorter-1280x800.png) | 网格列数和橙色选中边框已对照。应用缩略图来自后台位图，字宽和部分图表标注有差异。 |
| 放映 | [对照](../../build/m4/parity/show-1400x900.png) | [对照](../../build/m4/parity/show-1280x800.png) | 同样显示第一组动画后画面与黑色背景。应用的离屏图显示可点击工具条。 |
| 演讲者视图 | [对照](../../build/m4/parity/presenter-1400x900.png) | [对照](../../build/m4/parity/presenter-1280x800.png) | 当前页、下一页、备注、页码和计时均有对应控件。原型与应用的计时基点、备注区底色和页脚按钮量度有差异。 |
| 绘图工具 | [对照](../../build/m4/parity/shape-context-1400x900.png) | [对照](../../build/m4/parity/shape-context-1280x800.png) | 两侧选中同一个题头文本框。应用上下文选项卡沿用共享功能区布局。 |
| 图片工具 | [对照](../../build/m4/parity/photo-context-1400x900.png) | [对照](../../build/m4/parity/photo-context-1280x800.png) | 原型选中图片后显示绘图工具。应用按计划显示图片工具，包含更换图片、裁剪和旋转。 |
| 表格工具 | [对照](../../build/m4/parity/table-context-1400x900.png) | [对照](../../build/m4/parity/table-context-1280x800.png) | 原型选中表格后显示绘图工具。应用按计划显示表格工具，行列与底纹来自真实表格。 |
| 深色主题 | [对照](../../build/m4/parity/dark-1400x900.png) | [对照](../../build/m4/parity/dark-1280x800.png) | 应用外壳切换深色，演示保留文档颜色。阴影、禁用控件和状态栏量度有差异。 |

窄窗口采用 M0 的 1024 宽。功能区可以横向滚动，截图保留两档高度。[1024×900](../../build/m4/parity/narrow-1024x900.png) · [1024×800](../../build/m4/parity/narrow-1024x800.png)

`basic.pptx` 三页 golden 已逐张核对。第 1 页是标题及夹具内的图像，第 2 页是旋转矩形及椭圆，第 3 页是表格。自动比较使用固定字体以保证跨机器可重复。[第 1 页](../../internal/slidepaint/testdata/basic-1.png) · [第 2 页](../../internal/slidepaint/testdata/basic-2.png) · [第 3 页](../../internal/slidepaint/testdata/basic-3.png)

## 功能与复验范围

- 计划中的对象与编辑、动画触发次序及幻灯片操作测试均通过。验收补充了实际舞台焦点和 Tab 缩进、跨页撤销、图片跨页粘贴、动画顺序重新打开以及清空备注后重复保存的回归测试。
- 后台 tan MCP 走通了形状与表格插入、上下文选项卡、主题切换和撤销。打印测试输出有效 PDF，覆盖每页 1、2、3、6 张和备注页。保存往返检查了图表部件字节、幻灯片关系与备注。
- Windows 和 Linux 的 `CGO_ENABLED=0 go build` 与 `go vet` 均通过。实际全屏切换、多显示器、物理打印机、系统输入法候选窗及 Microsoft PowerPoint 打开需由主会话进行本机复核。动画状态、放映流程和输入法挂接已有自动化覆盖。
- 静态图表支持柱、线、饼和圆环图，读取图表缓存。其余图表显示占位框，保留原有图表部件。DrawingML 自定义几何和下列预置几何使用外接矩形。路径渐变采用径向近似，复杂主题样式矩阵、复杂表格样式与缺失系统字体的度量仍存在兼容差异。
- 放映的保存覆盖效果预置编号、目标、触发、顺序及时间参数。OnePage Office 的播放效果由自身渲染器执行。飞入、浮入和部分强调效果在外部播放器中的行为细节仍需兼容验证。
- 网格和菜单开关使用演示文档会话状态。新建文件从空白宽屏开始，内置六种版式。

## 置灰与边界

M5 范围包括新建或编辑图表、音频、视频、SmartArt、录制旁白、排练计时、导出视频和切换声音。审阅区的拼写检查、新建批注、比较以及开始区的节显示预留入口。分享沿用外壳的 M5 标记。

## 性能

Apple M4、macOS arm64、Go 1.27.2，关闭 CGO。在基于真实 PPTX 结构的合成夹具上用 Tango CPU 渲染器测量 800×450 幻灯片。首屏包含打开 50 页和绘制首张。拖动包含移动、吸附、选择覆盖层和栅格化。动画包含效果求值、放映画面和栅格化。统计口径为本地离屏耗时。

| 场景 | 样本数 | P50 | P95 | 最慢 | 计划阈值 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 打开 50 页并绘制首张 | 8 | 12.26 ms | 17.45 ms | 17.45 ms | 1 s |
| 对象拖动帧 | 45 | 0.98 ms | 1.15 ms | 1.40 ms | 8 ms |
| 放映动画帧 | 45 | 1.82 ms | 2.51 ms | 2.77 ms | 16 ms |

```sh
ONEPAGE_M4_MEASURE=1 CGO_ENABLED=0 go test ./internal/shell -run '^TestMeasurePPT$' -count=1 -v
```

## 公共文件改动

| 文件 | 用途 |
| --- | --- |
| `internal/shell/ai.go` | 从当前可编辑对象构建转换快照并绘制演示预览。 |
| `internal/shell/commands.go` | 注册 PPT 功能区动作。 |
| `internal/shell/doc.go` | 公共撤销及重做入口分派到 PPT。 |
| `internal/shell/docinsert.go` | 共享功能区标签入口返回 PPT 的上下文标签。 |
| `internal/shell/docprint.go` | 公共打印入口打开 PPT 讲义配置。 |
| `internal/shell/docsave.go` | 公共保存及另存为分派到 PPTX。 |
| `internal/shell/document.go` | 原占位舞台改为演示绘制入口。 |
| `internal/shell/open.go` | 路由 PPTX 打开，绑定放映与保存窗口，接入保存冲突状态。 |
| `internal/shell/ribbonview.go` | PPT 选择器和下拉菜单分派，主题卡绘制。 |
| `internal/shell/shell.go` | 保存冲突、关闭确认、放映窗口和对象剪贴板接入。 |
| `internal/shell/statusbar.go` | 当前页、主题、备注开关和视图按钮接入。 |

`internal/ooxml/dml` 补充颜色变换、渐变源、线尾、文本框自动调整及文字属性，`internal/ooxml/pptx` 补充母版及版式显示属性、图片和图表关系、可编辑空白模板、背景与主题写入、动画保存顺序和撤销后的演示页结构。排版通过现有 `internal/layout.LayoutPara`、`Shaper`、`HitTest` 与 `CaretRect` 接入。

## 预置几何

几何路径来自 ECMA-376 第五版第 1 部分随附的 DrawingML 几何方程。[ECMA-376](https://ecma-international.org/publications-and-standards/standards/ecma-376/)

### 支持的 76 种

`arc`、`bentConnector3`、`bevel`、`blockArc`、`bracePair`、`bracketPair`、`can`、`chevron`、`chord`、`cloud`、`cloudCallout`、`cube`、`curvedConnector3`、`decagon`、`diamond`、`dodecagon`、`donut`、`downArrow`、`downArrowCallout`、`ellipse`、`flowChartDecision`、`flowChartDocument`、`flowChartProcess`、`foldedCorner`、`frame`、`halfFrame`、`heart`、`heptagon`、`hexagon`、`leftArrow`、`leftArrowCallout`、`leftRightArrow`、`lightningBolt`、`line`、`lineInv`、`moon`、`notchedRightArrow`、`octagon`、`parallelogram`、`pentagon`、`pie`、`quadArrow`、`rect`、`rightArrow`、`rightArrowCallout`、`round1Rect`、`round2DiagRect`、`round2SameRect`、`roundRect`、`rtTriangle`、`smileyFace`、`snip1Rect`、`snip2DiagRect`、`snip2SameRect`、`snipRoundRect`、`star10`、`star12`、`star16`、`star24`、`star32`、`star4`、`star5`、`star6`、`star7`、`star8`、`straightConnector1`、`stripedRightArrow`、`sun`、`trapezoid`、`triangle`、`upArrow`、`upArrowCallout`、`upDownArrow`、`wedgeEllipseCallout`、`wedgeRectCallout`、`wedgeRoundRectCallout`。

### 使用矩形回退的 111 种

`accentBorderCallout1`、`accentBorderCallout2`、`accentBorderCallout3`、`accentCallout1`、`accentCallout2`、`accentCallout3`、`actionButtonBackPrevious`、`actionButtonBeginning`、`actionButtonBlank`、`actionButtonDocument`、`actionButtonEnd`、`actionButtonForwardNext`、`actionButtonHelp`、`actionButtonHome`、`actionButtonInformation`、`actionButtonMovie`、`actionButtonReturn`、`actionButtonSound`、`bentArrow`、`bentConnector2`、`bentConnector4`、`bentConnector5`、`bentUpArrow`、`borderCallout1`、`borderCallout2`、`borderCallout3`、`callout1`、`callout2`、`callout3`、`chartPlus`、`chartStar`、`chartX`、`circularArrow`、`corner`、`cornerTabs`、`curvedConnector2`、`curvedConnector4`、`curvedConnector5`、`curvedDownArrow`、`curvedLeftArrow`、`curvedRightArrow`、`curvedUpArrow`、`diagStripe`、`doubleWave`、`ellipseRibbon`、`ellipseRibbon2`、`flowChartAlternateProcess`、`flowChartCollate`、`flowChartConnector`、`flowChartDelay`、`flowChartDisplay`、`flowChartExtract`、`flowChartInputOutput`、`flowChartInternalStorage`、`flowChartMagneticDisk`、`flowChartMagneticDrum`、`flowChartMagneticTape`、`flowChartManualInput`、`flowChartManualOperation`、`flowChartMerge`、`flowChartMultidocument`、`flowChartOfflineStorage`、`flowChartOffpageConnector`、`flowChartOnlineStorage`、`flowChartOr`、`flowChartPredefinedProcess`、`flowChartPreparation`、`flowChartPunchedCard`、`flowChartPunchedTape`、`flowChartSort`、`flowChartSummingJunction`、`flowChartTerminator`、`funnel`、`gear6`、`gear9`、`homePlate`、`horizontalScroll`、`irregularSeal1`、`irregularSeal2`、`leftBrace`、`leftBracket`、`leftCircularArrow`、`leftRightArrowCallout`、`leftRightCircularArrow`、`leftRightRibbon`、`leftRightUpArrow`、`leftUpArrow`、`mathDivide`、`mathEqual`、`mathMinus`、`mathMultiply`、`mathNotEqual`、`mathPlus`、`noSmoking`、`nonIsoscelesTrapezoid`、`pieWedge`、`plaque`、`plaqueTabs`、`plus`、`quadArrowCallout`、`ribbon`、`ribbon2`、`rightBrace`、`rightBracket`、`squareTabs`、`swooshArrow`、`teardrop`、`upDownArrowCallout`、`uturnArrow`、`verticalScroll`、`wave`。

## `scripts/check.sh` 完整输出

```text
==> gofmt -l .
==> go vet ./...
==> go test ./...
?   	onepage-office	[no test files]
ok  	onepage-office/internal/appinfo	(cached)
ok  	onepage-office/internal/command	(cached)
ok  	onepage-office/internal/convert/markdown	(cached)
ok  	onepage-office/internal/docview	(cached)
ok  	onepage-office/internal/icons	(cached)
ok  	onepage-office/internal/keys	(cached)
ok  	onepage-office/internal/kind	(cached)
ok  	onepage-office/internal/layout	(cached)
ok  	onepage-office/internal/ooxml	(cached)
?   	onepage-office/internal/ooxml/dml	[no test files]
ok  	onepage-office/internal/ooxml/docx	(cached)
ok  	onepage-office/internal/ooxml/opc	(cached)
ok  	onepage-office/internal/ooxml/pptx	(cached)
ok  	onepage-office/internal/ooxml/xmlx	(cached)
?   	onepage-office/internal/pdf/atomicfile	[no test files]
ok  	onepage-office/internal/pdf/cache	(cached)
ok  	onepage-office/internal/pdf/engine	(cached)
ok  	onepage-office/internal/pdf/ops	(cached)
ok  	onepage-office/internal/pdfview	(cached)
ok  	onepage-office/internal/ribbon	(cached)
ok  	onepage-office/internal/sheet	(cached)
ok  	onepage-office/internal/sheet/formula	(cached)
?   	onepage-office/internal/sheet/internal/address	[no test files]
ok  	onepage-office/internal/shell	(cached)
ok  	onepage-office/internal/slidepaint	(cached)
ok  	onepage-office/internal/slideview	(cached)
ok  	onepage-office/internal/store	(cached)
ok  	onepage-office/internal/theme	(cached)
ok  	onepage-office/internal/widget	(cached)
ok  	onepage-office/internal/workspace	(cached)
==> GOOS=windows go vet ./...
==> GOOS=linux go vet ./...
```
