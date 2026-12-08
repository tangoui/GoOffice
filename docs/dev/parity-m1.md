# M1 PDF 验收

本地验收报告位于 `/Users/admin/min/outputs/office-product/reports/m1/report.md`。该目录保存两档尺寸的原型并排截图、逐屏差异和完整检查记录。

复跑核心截图需要 Microsoft Edge、`tan mcp` 和 Python Pillow。脚本从只读原型生成三页可选中文字的预算报告 PDF，然后在后台启动 GoOffice。截图产物写入报告目录，测试 PDF 和 Edge 数据目录随截图会话清除。

```sh
PYTHONDONTWRITEBYTECODE=1 python3 scripts/shots/m1_capture.py
```

复跑 500 页 CPU 渲染测量时，每个新测试进程执行一次。测量从调用打开入口开始，到第一张 PDF 页面图参与绘制为止。

```sh
CGO_ENABLED=0 go test -c -o build/m1-perf.test ./internal/shell
cd internal/shell
GOOFFICE_PDF_PERF=1 /usr/bin/time -l ../../build/m1-perf.test -test.run '^TestM1PDF500Performance$' -test.v
```
