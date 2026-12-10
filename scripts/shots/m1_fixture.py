"""Print OnePage Office's three prototype pages into a selectable-text PDF fixture."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile

from capture import EDGE, PRODUCT, ROOT


def budget_fixture(output):
    output = Path(output).resolve()
    source = (PRODUCT / 'office-ui.html').read_text(encoding='utf-8')
    with tempfile.TemporaryDirectory(dir=output.parent, prefix='budget-fixture-') as directory:
        scratch = Path(directory)
        page = scratch / 'budget.html'
        page.write_text(source + '''
<style>
@page { size: A4; margin: 0 }
html, body { margin: 0 !important; padding: 0 !important; background: #fff !important }
body > :not(#print-fixture) { display: none !important }
#print-fixture { display: block; width: 210mm; print-color-adjust: exact; -webkit-print-color-adjust: exact }
#print-fixture .pg { --pw: 210mm; box-sizing: border-box; width: 210mm; height: 297mm;
  max-width: none; box-shadow: none; break-inside: avoid; break-after: page; }
#print-fixture .pg:last-child { break-after: auto }
</style>
<script>
  document.title = '2026 年度预算报告';
  window.__ev(`
    const fixture = document.createElement('div');
    fixture.id = 'print-fixture';
    PAGES.forEach(html => {
      const article = document.createElement('article');
      article.className = 'pg';
      article.innerHTML = html;
      article.querySelectorAll('.pin[data-ann]').forEach(pin => pin.remove());
      article.querySelectorAll('mark[data-ann],u[data-ann]').forEach(mark => {
        mark.replaceWith(document.createTextNode(mark.textContent));
      });
      fixture.append(article);
    });
    document.body.append(fixture);
  `);
</script>
''', encoding='utf-8')
        args = [os.getenv('EDGE_BIN', EDGE), '--headless=new', '--disable-background-networking',
                '--no-first-run', '--no-pdf-header-footer', '--generate-pdf-document-outline',
                f'--user-data-dir={scratch / "edge"}', f'--print-to-pdf={scratch / "pages.pdf"}', page.as_uri()]
        subprocess.run(args, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, timeout=35)
        pages = scratch / 'pages.pdf'
        raw = pages.read_bytes()
        if not raw.startswith(b'%PDF-'):
            raise RuntimeError('Edge did not produce a PDF fixture')
        # Edge emits Type 3 font descriptors despite its PDF 1.4 header.
        # The version fields have equal length, so object offsets stay valid.
        if raw.startswith(b'%PDF-1.4'):
            pages.write_bytes(b'%PDF-1.7' + raw[len(b'%PDF-1.4'):])
        annotate_fixture(pages, output)
    return output


def annotate_fixture(source, output, variant='budget'):
    subprocess.run(['go', 'run', './internal/pdf/testdata/budget', '-variant', variant,
                    str(source), str(output)], cwd=ROOT, check=True, timeout=45)


if __name__ == '__main__':
    budget_fixture(sys.argv[1])
