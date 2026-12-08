#!/bin/sh
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
prototype="${1:-$root/../outputs/office-product/office-ui.html}"
edge="${EDGE_BIN:-/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge}"
output="$root/internal/ribbon/testdata/ribbon_golden.json"

mkdir -p "$root/build" "$(dirname "$output")"
work=$(mktemp -d "$root/build/ribbon-golden.XXXXXX")
trap 'rm -rf "$work"' EXIT

# Append the extraction hook to a temporary copy of the reference.
{
	cat "$prototype"
	printf '%s\n' '<script>
	const data = document.createElement("pre");
	data.id = "ribbon-golden";
	data.textContent = __ev("JSON.stringify({RIB, RIB_PPT_CTX, RIB_DOC_CTX})");
	document.body.append(data);
	</script>'
} > "$work/prototype.html"

"$edge" --headless=new --disable-background-networking --no-first-run \
	--user-data-dir="$work/profile" --dump-dom "file://$work/prototype.html" \
	> "$work/dom.html"

python3 - "$work/dom.html" "$work/ribbon.json" <<'PY'
import json
import sys
from html.parser import HTMLParser
from pathlib import Path


class ExtractGolden(HTMLParser):
    active = False
    data = ""

    def handle_starttag(self, tag, attrs):
        if tag == "pre" and dict(attrs).get("id") == "ribbon-golden":
            self.active = True

    def handle_endtag(self, tag):
        if tag == "pre":
            self.active = False

    def handle_data(self, data):
        if self.active:
            self.data += data


parser = ExtractGolden()
parser.feed(Path(sys.argv[1]).read_text(encoding="utf-8"))
golden = json.loads(parser.data)
Path(sys.argv[2]).write_text(json.dumps(golden, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
PY
mv "$work/ribbon.json" "$output"
