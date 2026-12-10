# OnePage Office M2 表格界面验收

[验收报告和 28 张并排图](../../../../outputs/office-product/reports/m2/report.md)包含提交记录、公共文件改动、逐屏差异和性能数据。报告使用工作区指定的归档目录。

性能复核记录了 CPU 离屏滚动、原生连续滚动、原生逐次自动化滚动和冷进程首字绘制，并附公式栏字体对比图。

## 复验

```sh
scripts/check.sh
CGO_ENABLED=0 go test ./internal/shell -run '^TestXLSViewportTiming$' -bench '^BenchmarkXLSRecalculation$' -benchtime=5x -count=3 -v
ONEPAGE_XLS_PERF=1 CGO_ENABLED=0 go test ./internal/shell -run '^TestXLSViewportTiming$' -count=1 -v
```

销售夹具位于 `internal/core/sheet/testdata/m2/四季度销售汇总.xlsx`。回归测试包含 200 万格的全选删除与撤销、表格行列与标签操作、输入法组合及填充柄指针操作。
