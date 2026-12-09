"""Compare the M1 reading and conversion surfaces at both acceptance sizes."""

import argparse
import base64
import json
import os
import shutil
from pathlib import Path
import tempfile
import time

from PIL import Image

from capture import CASES, PRODUCT, ROOT, TangoMCP, combine, prototype_shot, verify_png
from m1_fixture import annotate_fixture


SCENES = {
    'home-light': (0, '', (('tab', '首页'),)),
    'file-menu': (0, '', (('button', '文件'), ('menuitem', '新建'))),
    'pdf-home': (3, '', ()),
    'annots': (4, 'sideTab="annots";renderSide();',
               (('last-tab', '批注'), ('start-tools', ''))),
    'annots-selected': (4, 'sideTab="annots";renderSide();pickAnn("a1",false);',
                        (('last-tab', '批注'), ('start-tools', ''), ('button', '高亮批注'))),
    'inline-text': (5,
                    'const a=newAnn("text",document.querySelector("#pg1"),{x:23,y:47,w:27,h:5,text:"预算修订"});'
                    'renderAllLayers();pickAnn(a.id,false);editAnnText(a.id);',
                    (('button', '文本框'), ('canvas-text', '预算修订'))),
    'all-tools': (5,
        'const p=document.querySelector("#pg1");'
        'for(const [i,k] of ["rect","ellipse","line","arrow","pen","text","img","link","st"].entries()){'
        'const a=newAnn(k,p,{x:13+(i%3)*26,y:55+Math.floor(i/3)*7,w:16,h:3.5,'
        'pts:[[0,0],[.4,.9],[.7,.2],[1,1]],text:k==="text"?"预算批注":k==="st"?"删除线":""});'
        'if(k==="st"){const e=document.createElement("s");e.className="st";e.textContent="删除线";'
        'Object.assign(e.style,{position:"absolute",left:a.x+"%",top:a.y+"%"});p.append(e)}}'
        'renderAllLayers();sideTab="annots";renderSide();pickAnn(ANN[0].id,false);',
        (('last-tab', '批注'), ('button', '高亮批注'))),
    'signature': (6, 'openSig();', (('button', '签名'),)),
    'stamp': (6, 'stamp("已审核","#e5484d");goPage(3);',
              (('thumb', '第 3 页'), ('wait-image', 'PDF 第 3 页'))),
    'pdf-tools': (8, 'show("tools");renderToolPage();', ()),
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
    'password': (10, 'dialog({title:"输入密码",w:420,ok:"打开",body:`<div class="note">2026 年度预算报告.pdf</div>'
        '<div class="frow"><span>打开密码</span><input class="fin" type="password"></div>`});', ()),
}


def act(mcp, session, kind, value, width, height):
    if kind == 'key':
        mcp.call('tango_ui_key', session=session, keys=value)
    elif kind == 'right':
        mcp.call('tango_ui_click', session=session, x=(width-40)/2, y=266, button='right')
    elif kind == 'text':
        mcp.find(session, 'textbox', '在文档中查找')
        mcp.call('tango_ui_type', session=session, text=value)
    elif kind.startswith('last-'):
        node = mcp.call('tango_ui_find', session=session, query=dict(role=kind[5:], name=value, nth=-1),
                        timeoutMs=3000)['structuredContent']['node']
        bounds = node['bounds']
        mcp.call('tango_ui_click', session=session, x=bounds['x']+bounds['w']/2, y=bounds['y']+bounds['h']/2)
    elif kind == 'thumb':
        bounds = mcp.find(session, 'button', value)['bounds']
        mcp.call('tango_ui_click', session=session, x=bounds['x']+bounds['w']/2,
                 y=min(bounds['y']+bounds['h']/2, height-40))
    elif kind == 'canvas-text':
        mcp.call('tango_ui_click', session=session, x=width/2-185, y=560)
        mcp.find(session, 'textbox', '编辑文本框批注')
        mcp.call('tango_ui_type', session=session, text=value)
    elif kind == 'wait-image':
        mcp.call('tango_ui_find', session=session, query=dict(role='image', name=value), timeoutMs=20000)
    elif kind == 'start-tools':
        for name in ('选择', '抓手', '高亮', '下划线'):
            node = mcp.find(session, 'button', name)
            if 'disabled' in node.get('states', ''):
                raise RuntimeError(f'{name} incorrectly disabled in the PDF Start ribbon')

    else:
        mcp.click(session, kind, value)


def document_shot(mcp, data, work, case, width, height, paths, actions):
    (data / 'settings.json').write_text(json.dumps({'Theme': 'dark' if case == 'dark-pdf' else 'light', 'Chrome': 'mac'}))
    env = [f'GOOFFICE_DATA_DIR={data}', f'GOOFFICE_WINDOW_SIZE={width}x{height}', 'GOOFFICE_PARITY_CAPTURE=1']
    if case == 'pdf-tools':
        env.append('GOOFFICE_PARITY_TOOLS=1')
    session = mcp.call('tango_app_start', target='.', args=[str(p) for p in paths], env=env)['structuredContent']['session']
    try:
        query = dict(role='dialog', name='输入密码') if case == 'password' else dict(role='tab', name='PDF 工具' if case == 'pdf-tools' else paths[0].name)
        mcp.call('tango_ui_find', session=session, query=query, timeoutMs=15000)
        if case not in ('password', 'pdf-tools'):
            mcp.call('tango_ui_find', session=session, query=dict(role='image', name='PDF 第 1 页'), timeoutMs=20000)
        if case in ('thumbs', 'pdf-home', 'dark-pdf', 'dual', 'page-organize'):
            mcp.call('tango_ui_find', session=session, query=dict(role='image', name='PDF 缩略图第 1 页'), timeoutMs=20000)
        for role, value in actions:
            act(mcp, session, role, value, width, height)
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
        budget = work / '2026 年度预算报告.pdf'
        shutil.copyfile(ROOT / 'internal/core/pdf/testdata' / budget.name, budget)
        variants = {'all-tools': 'tools', 'stamp': 'stamp', 'password': 'encrypted'}
        inputs = {}
        for case in selected:
            if case in variants:
                folder = work / case
                folder.mkdir()
                path = folder / budget.name
                annotate_fixture(budget, path, variants[case])
                inputs[case] = [path]
        if 'pdf-tools' in selected:
            attachments = [work / '附件一：区域明细.pdf', work / '附件二：董事会决议.pdf']
            for attachment in attachments:
                shutil.copyfile(budget, attachment)
            inputs['pdf-tools'] = [budget, *attachments]
        for width, height in ((1400, 900), (1280, 800)):
            for case in selected:
                step, js, actions = SCENES[case]
                CASES[case] = ('home' if case in ('password', 'home-light') else 'pdf', '开始')
                reference = work / 'prototype.png'
                prototype_shot(work, source + f'<script>setTimeout(()=>__ev({json.dumps(js)}),0)</script>',
                               reference, case, width, height)
                app = document_shot(mcp, data, work, case, width, height, inputs.get(case, [budget]), actions)
                name = f'task-{step}-{case}-{width}x{height}.png'
                combine(reference, app, args.report / name, width, height)
                print(name, flush=True)


if __name__ == '__main__':
    main()
