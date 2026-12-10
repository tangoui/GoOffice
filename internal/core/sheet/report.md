# OnePage Office 引擎 C · 表格

分支 `engine/sheet`，基线 `bcd72aa`。七个任务已实现，提交保留在本地，等待主会话复核。

## 本地提交

| 任务 | 提交 | 内容 |
| --- | --- | --- |
| 1 | `c4831c3` | 地址、范围和稀疏单元格模型 |
| 2 | `800e9a3` | XLSX 与 CSV、夹具、原子保存和未知部件保留 |
| 3 | `cd47104` | 编辑操作、批次回滚、撤销和恢复 |
| 4 | `c3d2f41` | 引用词法、公式依赖、循环检测与增量重算 |
| 5 | `f53bf11` | 行列结构变更中的引用和区域平移 |
| 6 | `f27ad72` | 排序、筛选、填充、条件格式与选择性粘贴 |
| 7 | `HEAD` | 基准、报告、公式缓存写回、筛选可见性回归和读取分配优化 |

## 对外 Go API

| 部分 | API |
| --- | --- |
| 地址 | `Ref`、`Range`、`ParseRef`、`FormatRef`、`ParseRange`、`MaxRows`、`MaxCols` |
| 工作簿 | `NewWorkbook`、`Open`、`OpenCSV`、`Close`、`Save`、`Sheets`、`Sheet`、`ActiveSheet`、`SetActiveSheet`、`Style` |
| 稀疏工作表 | `Name`、`Cell`、`Bounds`、`ColWidth`、`RowHeight`、`Hidden`、`Merges`、`Freeze`、`Iter`。值由 `Value` 和 `ValueKind` 表示 |
| 编辑与历史 | `Op`、`Do`、`Undo`、`Redo`、`Dirty`、`OnChange`、`Change` |
| 编辑操作 | `SetCells`、`SetStyle`、`StylePatch`、`InsertRows`、`DeleteRows`、`InsertCols`、`DeleteCols`、`Merge`、`Unmerge`、`SetColWidth`、`SetRowHeight`、`SetHidden`、`SetFreeze`、`AddSheet`、`DeleteSheet`、`RenameSheet`、`MoveSheet` |
| 公式 | `Recalc`、`CircularRefs`。子包 `formula` 提供 `Refs`、`Shift`、`ShiftFrom`、`Translate`、`Rename` 和 `Functions` |
| 数据 | `SortOp`、`SortKey`、`SetFilter`、`Sheet.FilterValues`、`Sheet.RowVisible`、`FillSeries`、`Workbook.FillSeries`、`AddCondFmt`、`CondRule`、`Sheet.CondStyle` |
| 剪贴板 | `Clip`、`ClipFromTSV`、`ClipToTSV`、`PasteSpecial`。粘贴内容、转置、运算和跳过空单元可组合 |

工作簿和工作表由调用方串行使用。后台 `Recalc` 期间可以读稀疏模型，编辑、保存、切换当前工作表和关闭都在重算返回后进行。打开、保存和重算接受 `context.Context`。编辑批次按计划中的同步 API 执行。读完工作簿调用 `Close` 释放 excelize 临时文件。

首行是筛选表头。`SetFilter.Allowed == nil` 清除该列规则，空列表隐藏该列所有数据行。`Workbook.FillSeries` 通过样式识别 Excel 日期序列。`FillSeries` 可从日期字符串推断按天或按月扩展。CSV 和 TSV 导入将字段按原始文本保留，包含前导零和带引号的换行。

## 验收与测试

- `TestCircular` 验证环内格子返回 `#REF!`，且只有环内成员进入 `CircularRefs`。
- `TestDeleteRowAdjustsRefs`、`TestDeleteColAdjustsRefs` 和 `TestMergeShift` 覆盖单格引用失效、范围收缩，以及合并、条件格式和筛选区域的平移。
- `TestCSVDetect` 覆盖 GBK、UTF-8 BOM、分号和字段内换行。
- `TestPreserveUnknownParts` 对比另存前后的图表、透视表、VBA、自定义 XML 和包关系原始字节，以及内容类型登记。
- `TestSaveRecalculatedValues` 和 `TestSaveUpdatesFilteredRowsAfterEdit` 验证另存重开后的公式缓存类型和筛选行可见性。
- 纯 Go 的 Windows 与 Linux 交叉构建均退出 0。开发时磁盘空间不足曾中断检查，恢复空间后重新通过。

`scripts/check.sh` 完整输出

```text
==> gofmt -l .
==> go vet ./...
==> go test ./...
?   	onepage-office	[no test files]
ok  	onepage-office/internal/core/appinfo	(cached)
ok  	onepage-office/internal/ui/command	(cached)
ok  	onepage-office/internal/ui/icons	(cached)
ok  	onepage-office/internal/ui/keys	(cached)
ok  	onepage-office/internal/core/kind	(cached)
ok  	onepage-office/internal/ui/ribbon	(cached)
ok  	onepage-office/internal/core/sheet	(cached)
ok  	onepage-office/internal/core/sheet/formula	(cached)
?   	onepage-office/internal/core/sheet/internal/address	[no test files]
ok  	onepage-office/internal/ui/shell	(cached)
ok  	onepage-office/internal/core/store	(cached)
ok  	onepage-office/internal/ui/theme	(cached)
ok  	onepage-office/internal/ui/widget	(cached)
ok  	onepage-office/internal/core/workspace	(cached)
==> GOOS=windows go vet ./...
==> GOOS=linux go vet ./...
```

## 性能基准

2026-12-08 21:30:31 CST 在 Apple M4、macOS arm64、Go 1.27.2 上测量。此前 MinCode 的 macOS 性能测试已中止。相邻会话仍有开发活动，重算三次结果的波动保留在记录中。夹具包含完整的 100,000 行 × 20 列，利用 OOXML 允许省略连续坐标的规则，使文件压缩后约 170 KiB。

| 基准 | 三次实测范围 | 计划目标 |
| --- | --- | --- |
| 打开 200 万个数字格 | 1.18–1.26 秒 | ≤ 3 秒 |
| 遍历 50 × 20 的可视区 | 33.5–38.5 微秒，0 分配 | — |
| 改一格并重算 10,000 个直接引用 | 51.5–217.0 毫秒 | ≤ 500 毫秒 |
| 带撤销记录粘贴 1,000 格 | 0.39–0.57 毫秒 | — |

```text
CGO_ENABLED=0 go test ./internal/sheet -run '^$' -bench '^(BenchmarkOpenBig|BenchmarkIterViewport|BenchmarkRecalcFanout10k|BenchmarkSetCellsPaste1000)$' -benchmem -benchtime=200ms -count=3
2026-12-08 21:30:31 CST
goos: darwin
goarch: arm64
pkg: onepage-office/internal/core/sheet
cpu: Apple M4
BenchmarkOpenBig-10              	       1	1183533417 ns/op	1391459680 B/op	25005717 allocs/op
BenchmarkOpenBig-10              	       1	1216868917 ns/op	1391269024 B/op	25004627 allocs/op
BenchmarkOpenBig-10              	       1	1257546542 ns/op	1391263480 B/op	25004617 allocs/op
BenchmarkIterViewport-10         	    7020	     33547 ns/op	       0 B/op	       0 allocs/op
BenchmarkIterViewport-10         	    7004	     33934 ns/op	       0 B/op	       0 allocs/op
BenchmarkIterViewport-10         	    7141	     38459 ns/op	       0 B/op	       0 allocs/op
BenchmarkRecalcFanout10k-10      	       4	  51538760 ns/op	36377258 B/op	  621460 allocs/op
BenchmarkRecalcFanout10k-10      	       1	 217026791 ns/op	36342144 B/op	  613998 allocs/op
BenchmarkRecalcFanout10k-10      	       2	 101363729 ns/op	36334788 B/op	  613942 allocs/op
BenchmarkSetCellsPaste1000-10    	     399	    573727 ns/op	  599172 B/op	    4016 allocs/op
BenchmarkSetCellsPaste1000-10    	     457	    525911 ns/op	  599027 B/op	    4016 allocs/op
BenchmarkSetCellsPaste1000-10    	     663	    394845 ns/op	  598714 B/op	    4015 allocs/op
PASS
ok  	onepage-office/internal/core/sheet	10.287s
```

## 依赖与许可证

| 模块 | 版本 | 许可证 |
| --- | --- | --- |
| `github.com/xuri/excelize/v2` | v2.10.1 | BSD-3-Clause |
| `github.com/richardlehane/mscfb` | v1.0.6 | Apache-2.0 |
| `github.com/richardlehane/msoleps` | v1.0.6 | Apache-2.0 |
| `github.com/tiendc/go-deepcopy` | v1.7.2 | MIT |
| `github.com/xuri/efp` | v0.0.1 | BSD-3-Clause |
| `github.com/xuri/nfp` | v0.0.2-0.20250530014748-2ddeb826f9a9 | BSD-3-Clause |
| `golang.org/x/crypto` | v0.57.0 | BSD-3-Clause |
| `golang.org/x/text` | v0.43.0，项目已有依赖，改为直接引用 | BSD-3-Clause |

## 已知限制

- 排序按值类型和 Unicode 文本顺序比较，中文拼音排序留待后续。
- 公式依赖图覆盖静态 A1 地址、矩形、整行整列及跨表引用。动态引用、结构化引用、名称和外部工作簿引用的失效传播不完整。公式求值覆盖范围取决于 excelize。excelize 的结果 API 是字符串，部分返回数字形文本的函数存在类型推断歧义。
- 筛选模型支持值列表。高级原生筛选条件及手动隐藏与筛选隐藏同时作用于同一行时的归属，受 XLSX 结构和 excelize API 限制。条件格式预览实现计划中的规则子集，重叠时展示第一个匹配规则。
- 另存测试对不透明 ZIP 部件逐字节验证。被编辑的 OOXML 部件由 excelize 序列化，任意嵌套扩展节点和图表、透视表或 VBA 在 Excel 中的交互行为未经完整应用级验证。加密工作簿和旧版二进制 XLS 留待后续。
- 结构编辑的撤销会保留完整工作簿快照，大表频繁结构编辑会增加内存开销。大表打开的累计分配约 1.39 GB，基准的 `B/op` 记录总分配量。
- 当前实现完成分支自查，独立复核由主会话进行。
