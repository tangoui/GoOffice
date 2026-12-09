"""Build the editable five-slide prototype deck from the OOXML test package."""
import sys
from pathlib import Path
from xml.etree import ElementTree as ET
from xml.sax.saxutils import escape
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parents[2]
SOURCE = ROOT / "ooxml" / "testdata" / "ext.pptx"
P = "http://schemas.openxmlformats.org/presentationml/2006/main"
A = "http://schemas.openxmlformats.org/drawingml/2006/main"
R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
C = "http://schemas.openxmlformats.org/drawingml/2006/chart"
NS = f'xmlns:p="{P}" xmlns:a="{A}" xmlns:r="{R}"'
TREE = '<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>'
W, H = 12192000, 6858000


def solid(rgb):
    return f'<a:solidFill><a:srgbClr val="{rgb}"/></a:solidFill>'


def gradient():
    stops = ''.join(f'<a:gs pos="{at}"><a:srgbClr val="{rgb}"/></a:gs>'
                    for at, rgb in ((0, "0F2A6B"), (60000, "1E4FD8"), (100000, "5D87FF")))
    return f'<a:gradFill><a:gsLst>{stops}</a:gsLst><a:lin ang="2700000" scaled="1"/></a:gradFill>'


def frame(x, y, w, h, tag="a"):
    return (f'<{tag}:xfrm><a:off x="{round(x*W/100)}" y="{round(y*H/100)}"/>'
            f'<a:ext cx="{round(w*W/100)}" cy="{round(h*H/100)}"/></{tag}:xfrm>')


def shape(i, x, y, w, h, value="", size=2.4, rgb="334155", bold=False,
          geom="", fill="", align="l", ph=None, anchor="t", lines=1.3, bullet=False):
    name = escape(value.split("\n")[0] or geom)
    place = f'<p:ph type="{ph}"/>' if ph else ''
    p = (f'<p:sp><p:nvSpPr><p:cNvPr id="{i}" name="{name}"/><p:cNvSpPr txBox="1"/>'
         f'<p:nvPr>{place}</p:nvPr></p:nvSpPr><p:spPr>'+frame(x,y,w,h))
    if geom:
        p += f'<a:prstGeom prst="{geom}"><a:avLst/></a:prstGeom>'+solid(fill)
    p += '</p:spPr>'
    if value:
        p += (f'<p:txBody><a:bodyPr lIns="97536" tIns="60960" rIns="97536" bIns="60960" anchor="{anchor}"/>'
              '<a:lstStyle/>')
        for line in value.split("\n"):
            mark = '<a:buChar char="•"/>' if bullet else ''
            p += (f'<a:p><a:pPr algn="{align}"><a:lnSpc><a:spcPct val="{round(lines*100000)}"/>'
                  f'</a:lnSpc>{mark}</a:pPr><a:r><a:rPr sz="{round(size*960)}" b="{int(bold)}">'
                  f'{solid(rgb)}<a:latin typeface="PingFang SC"/></a:rPr><a:t>{escape(line)}</a:t></a:r></a:p>')
        p += '</p:txBody>'
    return p+'</p:sp>'


def slide(bg, body, transition):
    return (f'<p:sld {NS}><p:cSld><p:bg><p:bgPr>{bg}<a:effectLst/></p:bgPr></p:bg>'
            f'<p:spTree>{TREE}{body}</p:spTree></p:cSld>'
            f'<p:transition spd="med"><p:{transition}/></p:transition></p:sld>')


def shape_chart():
    return (f'<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="3" name="图表"/>'
            f'<p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>{frame(8,24,84,66,"p")}'
            f'<a:graphic><a:graphicData uri="{C}"><c:chart xmlns:c="{C}" r:id="rIdChart"/>'
            '</a:graphicData></a:graphic></p:graphicFrame>')


first = ''.join([
    shape(2,9,29,60,6,"2 0 2 7  春 季 新 品 发 布",2.1,"C9D4F0"),
    shape(3,9,37.5,78,28,"更轻，更快，\n更懂你的工作方式",6.2,"FFFFFF",True,ph="title",lines=1.15),
    shape(4,9,67,72,7,"GoOffice 2.0 · 让每一份文件都好打开、好处理",2.3,"F1F4FD",ph="subTitle"),
    shape(5,9,85,50,6,"2027 年 3 月 18 日 · 上海",1.7,"CDD9FA"),
])
second = shape(2,7,7,86,11,"这一年，我们做到了",3.6,"0F2A6B",True,ph="title")
for i,(big,small) in enumerate([("320 万","月活跃用户，同比增长 2.4 倍"),("0.8 秒","打开 300 页 PDF 的平均时间"),("4.9 分","应用商店平均评分，来自 1.2 万条评价")]):
    x = 8+i*29
    second += shape(3+i*3,x,28,26,44,geom="roundRect",fill="EDF1FC")
    second += shape(4+i*3,x+.2,30,25,16,big,4.6,"1E4FD8",True)
    second += shape(5+i*3,x+.2,44,25,23,small,1.7,"475569")
third = shape(2,7,10,46,11,"全新的 PDF 体验",3.6,"0F2A6B",True,ph="title")
third += shape(3,7,27,46,52,"手写签名，一次保存，处处可用\n批注实时同步，团队一起审阅\n扫描件识别，准确率提升到 99.2%\n超大文件不卡顿，2,000 页随便翻",2.1,bullet=True,lines=1.7)
third += shape(4,57,18,36,64,geom="roundRect",fill="DCE5F9")
third += shape(5,60,24,20,50,geom="roundRect",fill="FFFFFF")
third += shape(6,73,33,17,42,geom="roundRect",fill="FFFFFF")
fourth = shape(2,7,7,86,11,"各渠道用户增长（万人）",3.6,"0F2A6B",True,ph="title")+shape_chart()
fifth = shape(2,10,36,80,18,"谢谢",6,"FFFFFF",True,align="ctr",anchor="ctr",ph="title")
fifth += shape(3,10,56,80,8,"现在下载，免费使用全部 PDF 功能",2.2,"C8CDD6",align="ctr")

with ZipFile(SOURCE) as package:
    files = {name: package.read(name).decode() if name.endswith((".xml",".rels")) else package.read(name)
             for name in package.namelist()}

for i,(bg,body,trans) in enumerate([(gradient(),first,"fade"),(solid("FFFFFF"),second,"push"),
                                   (solid("FFFFFF"),third,"fade"),(solid("FFFFFF"),fourth,"wipe"),
                                   (solid("0F172A"),fifth,"zoom")],1):
    files[f"ppt/slides/slide{i}.xml"] = slide(bg,body,trans)

def add_rel(source, close, id, kind, target):
    files[source] = files[source].replace(close,
        f'<Relationship Id="{id}" Type="{R}/{kind}" Target="{target}"/>{close}')

def part_type(path, kind):
    files["[Content_Types].xml"] = files["[Content_Types].xml"].replace("</Types>",
        f'<Override PartName="/{path}" ContentType="application/vnd.openxmlformats-officedocument.presentationml.{kind}+xml"/></Types>')

for i in (4,5):
    path = f"ppt/slides/slide{i}.xml"
    tag = f'<p:sldId id="{i+255}" r:id="rId{i}"/>'
    files["ppt/presentation.xml"] = files["ppt/presentation.xml"].replace("</p:sldIdLst>",tag+"</p:sldIdLst>")
    add_rel("ppt/_rels/presentation.xml.rels","</Relationships>",f"rId{i}","slide",f"slides/slide{i}.xml")
    files[f"ppt/slides/_rels/slide{i}.xml.rels"] = files["ppt/slides/_rels/slide3.xml.rels"]
    part_type(path,"slide")

for i,value in enumerate(["开场先放 15 秒产品短片，灯光暗下来再上这一页。","三个数字逐个出现，每个停顿两秒。","现场演示：在平板上签名，电脑上同步出现。","强调下半年的增长主要来自企业版。"],1):
    path=f"ppt/notesSlides/notesSlide{i}.xml"
    files[path] = f'<p:notes {NS}><p:cSld><p:spTree>{TREE}{shape(2,0,0,90,10,value,ph="body")}</p:spTree></p:cSld></p:notes>'
    if i>1:
        rel=f"ppt/notesSlides/_rels/notesSlide{i}.xml.rels"
        files[rel] = files["ppt/notesSlides/_rels/notesSlide1.xml.rels"].replace("slide1.xml",f"slide{i}.xml")
        part_type(path,"notesSlide")
        add_rel(f"ppt/slides/_rels/slide{i}.xml.rels","</Relationships>","rIdNotes","notesSlide",f"../notesSlides/notesSlide{i}.xml")

add_rel("ppt/slides/_rels/slide4.xml.rels","</Relationships>","rIdChart","chart","../charts/chart1.xml")
files["ppt/theme/theme1.xml"] = files["ppt/theme/theme1.xml"].replace('name="Fixture"','name="品牌蓝"').replace("336699","1E4FD8")
def points(tag, values):
    items = ''.join(f'<c:pt idx="{i}"><c:v>{v}</c:v></c:pt>' for i,v in enumerate(values))
    return f'<c:{tag}><c:ptCount val="{len(values)}"/>{items}</c:{tag}>'
files["ppt/charts/chart1.xml"] = (
    f'<c:chartSpace xmlns:c="{C}"><c:chart><c:plotArea><c:barChart>'
    '<c:barDir val="col"/><c:grouping val="clustered"/><c:ser><c:idx val="0"/><c:order val="0"/>'
    f'<c:cat>{points("strLit", ["2024","2025","2026 上半年","2026 下半年"])}</c:cat>'
    f'<c:val>{points("numLit", [48,66,90,127])}</c:val>'
    '</c:ser></c:barChart></c:plotArea></c:chart></c:chartSpace>')

with ZipFile(Path(sys.argv[1]), "w", ZIP_DEFLATED) as out:
    for filename, value in files.items():
        out.writestr(filename, value)
