"""Capture the M0 reference and the matching development windows."""

import argparse
import base64
import datetime as dt
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile
import time

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[2]
PRODUCT = ROOT.parent / "outputs" / "office-product"
EDGE = "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"
CASES = {
    "home-light": ("home", None),
    "home-dark": ("home", None),
    "home-win": ("home", None),
    "pdf-home": ("pdf", "开始"),
    "pdf-page": ("pdf", "页面"),
    "xls-home": ("xls", "开始"),
    "xls-formulas": ("xls", "公式"),
    "doc-home": ("doc", "开始"),
    "doc-review": ("doc", "审阅"),
    "ppt-home": ("ppt", "开始"),
    "ppt-animation": ("ppt", "动画"),
    "file-menu": ("pdf", None),
    "palette": ("pdf", None),
    "settings": ("home", None),
    "tooltip": ("pdf", None),
    "narrow": ("xls", "开始"),
}
PPT_RIBBON_CASES = {
    "ppt-insert": ("ppt", "插入"),
    "ppt-design": ("ppt", "设计"),
    "ppt-transitions": ("ppt", "切换"),
    "ppt-show": ("ppt", "放映"),
    "ppt-review": ("ppt", "审阅"),
    "ppt-view": ("ppt", "视图"),
    "ppt-tools": ("ppt", "工具"),
}
FILES = [
    ("pdf", "财务", "2026 年度预算报告.pdf", int(2.4 * 1024**2), 0, (9, 42), True),
    ("xls", "销售", "四季度销售汇总.xlsx", 186 * 1024, 0, (9, 15), True),
    ("doc", "下载", "会员系统需求说明.docx", 94 * 1024, 1, (18, 3), False),
    ("ppt", "市场", "新品发布会.pptx", int(12.8 * 1024**2), 2, (0, 0), False),
    ("pdf", "下载", "房屋租赁合同（扫描件）.pdf", int(8.1 * 1024**2), 3, (0, 0), False),
    ("xls", "运营", "2026 年会员增长.csv", 52 * 1024, 5, (0, 0), False),
]
KINDS = {"pdf": 1, "xls": 2, "doc": 3, "ppt": 4}
XLS_RIBBON_CASES = {
    "xls-insert": ("xls", "插入"),
    "xls-page": ("xls", "页面"),
    "xls-data": ("xls", "数据"),
    "xls-review": ("xls", "审阅"),
    "xls-view": ("xls", "视图"),
    "xls-tools": ("xls", "工具"),
}
SETTINGS_SECTIONS = {
    "settings-general": "常规",
    "settings-appearance": "外观",
    "settings-backup": "保存与备份",
    "settings-edit": "编辑",
    "settings-shortcuts": "快捷键",
    "settings-about": "关于",
    "settings-translation": "翻译",
    "settings-recording": "屏幕录制",
}
APP_CASES = CASES | XLS_RIBBON_CASES | PPT_RIBBON_CASES | {case: ("home", None) for case in SETTINGS_SECTIONS}


def sizes(case):
    if case in SETTINGS_SECTIONS:
        return [(1400, 900)]
    if case == "narrow":
        return [(1024, 900), (1024, 800)]
    return [(1400, 900), (1280, 800)]


def prototype_shot(work, source, out, case, width, height):
    page, tab = CASES[case]
    theme = "dark" if case == "home-dark" else "light"
    state = f'setTheme("{theme}");show("{page}");'
    if tab != "开始" and tab:
        state += f'ribTab["{page}"]={json.dumps(tab, ensure_ascii=False)};renderRibbon();'
    state += {
        "home-win": 'document.querySelector(\'.seg button[data-host="win"]\').click();',
        "file-menu": 'openFileMenu();openSub(document.querySelector(".menu.root"),'
                     'document.querySelector(".menu.root .mi"),fileMenuItems()[0].sub);',
        "palette": "openPal();",
        "settings": "settingsDialog(1);",
        "tooltip": 'showTip(document.querySelector(\'#ribbon [data-l="选择"]\'));',
    }.get(case, "")
    html = work / "reference.html"
    html.write_text(source + f"""
<style>
body {{padding:0;margin:0;overflow:hidden}}
.wrap {{width:{width}px;max-width:none;gap:0}}
.wrap > :not(.app) {{display:none !important}}
.app {{height:{height}px}}
</style>
<script>__ev({json.dumps(state, ensure_ascii=False)})</script>
""", encoding="utf-8")
    with (work / "edge.log").open("w") as log:
        args = [os.getenv("EDGE_BIN", EDGE), "--headless=new", "--disable-background-networking",
                "--no-first-run", f"--user-data-dir={work / 'edge'}", "--hide-scrollbars",
                f"--window-size={width},{height}", f"--screenshot={out}", html.as_uri()]
        try:
            subprocess.run(args, check=True, stdout=log, stderr=log, timeout=30)
        except (subprocess.CalledProcessError, subprocess.TimeoutExpired) as exc:
            raise RuntimeError((work / "edge.log").read_text()) from exc
    verify_png(out, width, height)


class TangoMCP:
    def __enter__(self):
        env = {**os.environ, "TANGO_LAUNCH_BACKGROUND": "1", "CGO_ENABLED": "0"}
        self.process = subprocess.Popen([os.getenv("TAN_BIN", "tan"), "mcp", "-root", str(ROOT)],
                                        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env)
        self.counter = 0
        self.rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                               "clientInfo": {"name": "onepage-office-parity", "version": "1"}})
        self.send({"method": "notifications/initialized"})
        return self

    def __exit__(self, kind, error, trace):
        self.process.stdin.close()
        try:
            self.process.wait(timeout=10)
        except subprocess.TimeoutExpired:
            self.process.terminate()
            self.process.wait(timeout=10)

    def send(self, req):
        self.process.stdin.write(json.dumps({"jsonrpc": "2.0", **req}) + "\n")
        self.process.stdin.flush()

    def rpc(self, method, params):
        self.counter += 1
        self.send(dict(id=self.counter, method=method, params=params))
        while line := self.process.stdout.readline():
            response = json.loads(line)
            if response.get("id") == self.counter:
                if "error" in response:
                    raise RuntimeError(response["error"]["message"])
                return response["result"]
        raise RuntimeError("tan mcp exited")

    def call(self, name, **args):
        result = self.rpc("tools/call", dict(name=name, arguments=args))
        if result.get("isError"):
            raise RuntimeError(result["content"][0]["text"])
        return result

    def find(self, session, role, name, **query):
        result = self.call("tango_ui_find", session=session, query=dict(role=role, name=name, **query), timeoutMs=3000)
        return result["structuredContent"]["node"]

    def click(self, session, role, name):
        r = self.find(session, role, name)["bounds"]
        self.call("tango_ui_click", session=session, x=r["x"] + r["w"]/2, y=r["y"] + r["h"]/2)

    def select_tab(self, session, name):
        for attempt in range(3):
            self.click(session, "tab", name)
            try:
                self.find(session, "tab", name, states=["selected"])
                return
            except RuntimeError:
                if attempt == 2:
                    raise


def sample_files(work, real_xls=False):
    outputs = []
    for k, directory, name, size, days, (hour, minute), star in FILES:
        path = work / "文稿" / directory / name
        path.parent.mkdir(parents=True, exist_ok=True)
        fixture = ROOT / "internal/core/sheet/testdata/m2" / name
        if real_xls and k == "xls" and fixture.is_file():
            shutil.copyfile(fixture, path)
        else:
            with path.open("wb") as f:
                f.truncate(size)
        opened = (dt.datetime.now().astimezone() - dt.timedelta(days=days)).replace(hour=hour, minute=minute, second=0)
        outputs.append({"Path": str(path), "Kind": KINDS[k], "Opened": opened.isoformat(), "Starred": star})
    return outputs


def app_shot(mcp, data, recents, out, case, width, height, missing_xls_tools=False):
    page, tab = APP_CASES[case]
    settings = {"Theme": "dark" if case == "home-dark" else "light", "Chrome": "win" if case == "home-win" else "mac", "Locale": "zh-CN"}
    for name, value in (("settings", settings), ("recent", recents)):
        (data / f"{name}.json").write_text(json.dumps(value, ensure_ascii=False), encoding="utf-8")
    env = [f"ONEPAGE_DATA_DIR={data}", f"ONEPAGE_WINDOW_SIZE={width}x{height}", "ONEPAGE_PARITY_FIXTURE=1",
           "ONEPAGE_PARITY_CAPTURE=1"]
    args = [doc["Path"] for doc in recents[:4]]
    session = mcp.call("tango_app_start", target=".", env=env, args=args)["structuredContent"]["session"]
    try:
        labels = dict(zip(("pdf", "xls", "doc", "ppt"), (Path(p).name for p in args)))
        mcp.select_tab(session, labels.get(page, "首页"))
        if page == "xls":
            mcp.find(session, "grid", "工作表网格")
        if tab and tab != "开始" and not (case == "xls-tools" and missing_xls_tools):
            mcp.select_tab(session, tab)
        if case == "file-menu":
            mcp.click(session, "button", "文件")
            mcp.click(session, "menuitem", "新建")
            mcp.find(session, "menuitem", "文字文档")
        if case == "palette":
            mcp.call("tango_ui_key", session=session, keys="Cmd+K")
            mcp.find(session, "dialog", "查找命令")
        if case == "settings":
            mcp.click(session, "button", "设置")
            mcp.click(session, "button", "外观")
            mcp.find(session, "button", "跟随系统")
        if case in SETTINGS_SECTIONS:
            mcp.click(session, "button", "设置")
            section = SETTINGS_SECTIONS[case]
            mcp.click(session, "button", section)
        if case == "tooltip":
            mcp.click(session, "button", "选择")
            time.sleep(.75)
            mcp.find(session, "tooltip", "选择")
        save_window(mcp, session, out, width, height)
    finally:
        mcp.call("tango_app_stop", session=session)


def ppt_ribbon_shots(mcp, data, app, frames, ppt_file, before_tools):
    (data / "settings.json").write_text(json.dumps({"Theme": "light", "Chrome": "mac", "Locale": "zh-CN"}), encoding="utf-8")
    for width, height in dict.fromkeys((w, h) for _, w, h, _ in frames):
        env = [f"ONEPAGE_DATA_DIR={data}", f"ONEPAGE_WINDOW_SIZE={width}x{height}", "ONEPAGE_PARITY_CAPTURE=1"]
        session = mcp.call("tango_app_start", target=".", env=env, args=[str(ppt_file)])["structuredContent"]["session"]
        try:
            mcp.find(session, "tab", ppt_file.name)
            mcp.find(session, "group", "幻灯片编辑区")
            for case, w, h, name in frames:
                if (w, h) != (width, height):
                    continue
                _, tab = APP_CASES[case]
                if case == "ppt-tools" and before_tools:
                    tab = "开始"
                mcp.select_tab(session, tab)
                save_window(mcp, session, app / name, width, height)
                print(f"app {name}", flush=True)
        finally:
            mcp.call("tango_app_stop", session=session)


def save_window(mcp, session, out, width, height):
    shot = mcp.call("tango_ui_screenshot", session=session)["content"][0]
    out.write_bytes(base64.b64decode(shot["data"]))
    scale = verify_png(out, width, height, allow_retina=True)
    if scale != 1:
        with Image.open(out) as original:
            scaled = original.convert("RGB").resize((width, height), Image.Resampling.LANCZOS)
        scaled.save(out)


def verify_png(path, width, height, allow_retina=False):
    with path.open("rb") as f:
        signature, _, kind, w, h = struct.unpack(">8sI4sII", f.read(24))
    allowed = {(width, height): 1}
    if allow_retina:
        allowed[(width * 2, height * 2)] = 2
    if signature != b"\x89PNG\r\n\x1a\n" or kind != b"IHDR" or (w, h) not in allowed:
        raise RuntimeError(f"{path.name} received {w}x{h}, expected {width}x{height} logical pixels")
    return allowed[(w, h)]


def combine(reference, app, out, width, height):
    image = Image.new("RGB", (2*width, height+28), "#f0f1f4")
    for x, label, path in ((0, "Prototype", reference), (width, "OnePage Office", app)):
        with Image.open(path) as shot:
            image.paste(shot, (x, 28))
        ImageDraw.Draw(image).text((x+12, 8), label, fill="#1d2129")
    image.save(out, optimize=True)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("mode", choices=["prototype", "app", "combine"])
    cli.add_argument("--out", type=Path, default=ROOT / "build" / "parity")
    cli.add_argument("--report", type=Path, default=PRODUCT / "reports" / "m0")
    cli.add_argument("--prototype", type=Path, default=PRODUCT / "office-ui.html")
    cli.add_argument("--case", action="append", choices=APP_CASES)
    cli.add_argument("--missing-xls-tools", action="store_true", help="Capture the tab strip on versions that lack the XLS tools tab")
    cli.add_argument("--before-ppt-tools", action="store_true",
                     help="capture the Home ribbon as evidence of the missing Tools tab in the baseline")
    cli.add_argument("--ppt-file", type=lambda value: Path(value).resolve(),
                     help="open a real presentation for desktop PPT cases")
    args = cli.parse_args()
    chosen = args.case or list(CASES)
    if args.ppt_file and not args.case:
        chosen = [case for case in CASES | PPT_RIBBON_CASES if case.startswith("ppt-")]
    if args.mode == "prototype" and any(case in PPT_RIBBON_CASES for case in chosen):
        cli.error("the extended PPT ribbon cases are available for desktop app captures only")
    if args.mode != "app" and any(case in XLS_RIBBON_CASES or case in SETTINGS_SECTIONS for case in chosen):
        cli.error("the extra XLS ribbon and settings cases are available only in app mode")
    if args.ppt_file is not None and not args.ppt_file.is_file():
        cli.error(f"presentation not found: {args.ppt_file}")
    if args.ppt_file is not None and any(not case.startswith("ppt-") for case in chosen):
        cli.error("--ppt-file requires PPT cases")
    if args.before_ppt_tools and not args.ppt_file:
        cli.error("--before-ppt-tools requires --ppt-file")
    frames = [(case, w, h, f"{case}-{w}x{h}.png") for case in chosen for w, h in sizes(case)]
    out = args.out.resolve()
    ref, app = out / "prototype", out / "app"
    for directory in (ref, app):
        directory.mkdir(parents=True, exist_ok=True)
    if args.mode == "combine":
        args.report.mkdir(parents=True, exist_ok=True)
        for _, w, h, name in frames:
            combine(ref / name, app / name, args.report / name, w, h)
        return
    with tempfile.TemporaryDirectory(dir=out, prefix="run-") as tmp:
        work = Path(tmp)
        if args.mode == "prototype":
            source = args.prototype.read_text(encoding="utf-8")
            for case, w, h, name in frames:
                prototype_shot(work, source, ref / name, case, w, h)
                print(f"prototype {name}", flush=True)
        else:
            recents = sample_files(work, real_xls=any(APP_CASES[case][0] == "xls" for case in chosen))
            data = work / "data"
            data.mkdir()
            with TangoMCP() as mcp:
                if args.ppt_file:
                    ppt_ribbon_shots(mcp, data, app, frames, args.ppt_file, args.before_ppt_tools)
                else:
                    for case, w, h, name in frames:
                        app_shot(mcp, data, recents, app / name, case, w, h, args.missing_xls_tools)
                        print(f"app {name}", flush=True)


if __name__ == "__main__":
    main()
