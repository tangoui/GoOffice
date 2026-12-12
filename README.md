# OnePage Office

OnePage Office 是以 Tango 原生界面构建的跨平台文档与 PDF 办公应用。

```sh
CGO_ENABLED=0 TANGO_LAUNCH_BACKGROUND=1 go run github.com/tangoui/tango/cmd/tan@v0.7.0 dev
scripts/check.sh
```

原型功能区更新后，运行 `scripts/proto/ribbon-golden.sh` 用 Edge 无头模式重新导出对照数据。脚本也接受原型 HTML 路径作为参数。

## 许可证

一页办公以 [GNU 通用公共许可证第 3 版（GPL-3.0）](LICENSE) 发布。第三方组件的许可证见应用内「关于 → 第三方许可」。
