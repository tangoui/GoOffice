# M1 PDF 验收

本地验收报告位于 `/Users/admin/min/outputs/office-product/reports/m1/report.md`。该目录保存两档尺寸的原型并排截图、逐屏差异和完整检查记录。

复跑截图需要 Microsoft Edge、`tan mcp` 和 Python Pillow。脚本使用仓库中的三页中文预算报告，然后在后台启动 OnePage Office。截图产物写入报告目录，派生的测试 PDF 和 Edge 数据目录随截图会话清除。

```sh
PYTHONDONTWRITEBYTECODE=1 python3 scripts/shots/m1_capture.py
```

从只读原型重新生成预算报告夹具时，脚本先打印可选择的中文正文，再写入四条 PDF 批注和一条关联回复。

```sh
PYTHONDONTWRITEBYTECODE=1 python3 scripts/shots/m1_fixture.py 'internal/core/pdf/testdata/2026 年度预算报告.pdf'
```

复跑 500 页 CPU 渲染测量时，每个新测试进程执行一次。测量从调用打开入口开始，到第一张 PDF 页面图参与绘制为止。

```sh
CGO_ENABLED=0 go test -c -o build/m1-perf.test ./internal/shell
cd internal/ui/shell
ONEPAGE_PDF_PERF=1 /usr/bin/time -l ../../build/m1-perf.test -test.run '^TestM1PDF500Performance$' -test.v
```

回归测试要求滚动每帧中位数不超过 8 ms，P95 不超过 16 ms。设 `ONEPAGE_PDF_PROFILE=1` 可记录界面构建、CPU 绘制以及从同一显示列表分别去掉位图和阴影后的墙钟耗时。
