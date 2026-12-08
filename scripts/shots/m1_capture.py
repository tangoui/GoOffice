"""Compare the M1 reading and conversion surfaces at both acceptance sizes."""

import argparse
import base64
import json
import os
from pathlib import Path
import tempfile
import time

from PIL import Image

from capture import CASES, PRODUCT, ROOT, TangoMCP, combine, prototype_shot, verify_png
from m1_fixture import budget_fixture


SCENES = {
    'thumbs': (4, '', ()),
    'outline': (4, 'sideTab="outline";renderSide();', (('tab', '目录'),)),
    'find': (4, 'openFind();document.querySelector("#find-in").value="2026";doFind("2026");',
             (('key', 'Cmd+F'), ('text', '2026'))),
    'text-selection': (10,
        'const h=document.querySelector(".pg h1");const r=document.createRange();'
        'r.selectNodeContents(h);getSelection().removeAllRanges();getSelection().addRange(r);'
        'const b=h.getBoundingClientRect();menu(ctxPdf(h.closest(".pg"),{}),b.left+20,b.bottom+8);',
        (('key', 'Cmd+A'), ('right', 'pdf'))),
    'page-organize': (7,
        'ribTab.pdf="页面";renderRibbon();thSel.add("p1");thSel.add("p2");renderThumbs();',
        (('tab', '页面'), ('button', '第 1 页'), ('key', 'Tab'), ('key', 'Shift+Space'))),
    'print-preview': (8, 'openPrint();', (('key', 'Cmd+P'),)),
    'to-ai': (9, 'show("ai");renderAI();', (('button', '转给 AI'),)),
    'dual': (10, 'setPdfDual(true);', (('last-button', '双页'),)),
    'dark-pdf': (10, 'setTheme("dark");', ()),
    'password': (10, 'dialog({title:"输入密码",w:420,ok:"打开",body:`<div class="note">encrypted.pdf</div>'
        '<div class="frow"><span>打开密码</span><input class="fin" type="password"></div>`});', ()),
}


def act(mcp, session, kind, value, width):
    if kind == 'key':
        mcp.call('tango_ui_key', session=session, keys=value)
    elif kind == 'right':
        mcp.call('tango_ui_click', session=session, x=(width-40)/2, y=266, button='right')
    elif kind == 'text':
        mcp.find(session, 'textbox', '在文档中查找')
        mcp.call('tango_ui_type', session=session, text=value)
    elif kind == 'last-button':
        node = mcp.call('tango_ui_find', session=session, query=dict(role='button', name=value, nth=-1),
                        timeoutMs=3000)['structuredContent']['node']
        bounds = node['bounds']
        mcp.call('tango_ui_click', session=session, x=bounds['x']+bounds['w']/2, y=bounds['y']+bounds['h']/2)
    else:
        mcp.click(session, kind, value)


def document_shot(mcp, data, work, case, width, height, path, actions):
    (data / 'settings.json').write_text(json.dumps({'Theme': 'dark' if case == 'dark-pdf' else 'light', 'Chrome': 'mac'}))
    env = [f'GOOFFICE_DATA_DIR={data}', f'GOOFFICE_WINDOW_SIZE={width}x{height}', 'GOOFFICE_PARITY_CAPTURE=1']
    session = mcp.call('tango_app_start', target='.', args=[str(path)], env=env)['structuredContent']['session']
    try:
        query = dict(role='dialog', name='输入密码') if case == 'password' else dict(role='tab', name=path.name)
        mcp.call('tango_ui_find', session=session, query=query, timeoutMs=15000)
        if case != 'password':
            mcp.call('tango_ui_find', session=session, query=dict(role='image', name='PDF 第 1 页'), timeoutMs=20000)
        for role, value in actions:
            act(mcp, session, role, value, width)
        if case == 'dual':
            mcp.call('tango_ui_find', session=session, query=dict(role='image', name='PDF 第 2 页'), timeoutMs=20000)
        time.sleep(1 if case in ('thumbs', 'outline', 'dark-pdf', 'print-preview') else .55)
        shot = mcp.call('tango_ui_screenshot', session=session)['content'][0]
        output = work / 'app.png'
        output.write_bytes(base64.b64decode(shot['data']))
        if verify_png(output, width, height, allow_retina=True) == 2:
            with Image.open(output) as im:
                im.convert('RGB').resize((width, height), Image.Resampling.LANCZOS).save(output)
        return output
    finally:
        mcp.call('tango_app_stop', session=session)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument('cases', nargs='*')
    cli.add_argument('--report', type=Path, default=PRODUCT / 'reports/m1')
    args = cli.parse_args()
    selected = args.cases or list(SCENES)
    for case in selected:
        if case not in SCENES:
            cli.error(f'unknown scene: {case}')
    os.environ['TANGO_RENDERER'] = 'cpu'
    source = (PRODUCT/'office-ui.html').read_text(encoding='utf-8')
    build = ROOT / 'build'
    build.mkdir(exist_ok=True)
    args.report.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=build, prefix='m1-capture-') as directory, TangoMCP() as mcp:
        work = Path(directory)
        data = work / 'data'
        data.mkdir()
        budget = budget_fixture(work / '2026 年度预算报告.pdf')
        for width, height in ((1400, 900), (1280, 800)):
            for case in selected:
                step, js, actions = SCENES[case]
                CASES[case] = ('home' if case == 'password' else 'pdf', '开始')
                reference = work / 'prototype.png'
                prototype_shot(work, source + f'<script>setTimeout(()=>__ev({json.dumps(js)}),0)</script>',
                               reference, case, width, height)
                path = ROOT / 'internal/pdf/testdata/encrypted.pdf' if case == 'password' else budget
                app = document_shot(mcp, data, work, case, width, height, path, actions)
                name = f'task-{step}-{case}-{width}x{height}.png'
                combine(reference, app, args.report / name, width, height)
                print(name, flush=True)


if __name__ == '__main__':
    main()
