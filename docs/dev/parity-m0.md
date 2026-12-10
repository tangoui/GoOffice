# OnePage Office M0 原型对照

验收报告和 32 张对比图在工作区的 [reports/m0](../../../outputs/office-product/reports/m0/report.md)。每张图左侧是 Edge 无头模式渲染的原型，右侧是 Tango MCP 截取的 OnePage Office 应用内容区。

## 复验

在仓库根目录执行以下命令。截图需要本机的 Edge、`tan mcp`、Python 3 和 Pillow。

```sh
scripts/check.sh
CGO_ENABLED=0 go test -tags tango_dev .
scripts/proto/shots.sh
scripts/shots/app-shots.sh
python3 scripts/shots/capture.py combine
```

两个截图脚本均接受可重复的 `--case` 参数，可用 `--help` 查看状态名。原型脚本读取临时副本并在副本内设置应用区域尺寸。应用脚本在临时数据目录放入六个仅用于界面验收的文件和最近记录。应用以后台方式启动，截图完成后由 MCP 停止对应进程。
