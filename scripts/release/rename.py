#!/usr/bin/env python3
"""Update the display name and package basename without changing the app ID."""

import argparse
import json
from pathlib import Path
import re


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("name", help="new display name")
    name = parser.parse_args().name.strip()
    if not re.search(r"[A-Za-z0-9]", name) or any(ord(char) < 32 for char in name):
        parser.error("the name must contain an ASCII letter or digit and no control characters")

    root = Path(__file__).resolve().parents[2]
    config_path = root / "tan.json"
    config_text = config_path.read_text(encoding="utf-8")
    old = json.loads(config_text)["name"]
    if name == old:
        return

    def quote(value):
        return json.dumps(value, ensure_ascii=False)

    config_text = config_text.replace('"name": ' + quote(old), '"name": ' + quote(name), 1)
    config_text = config_text.replace(quote(old + " <release@example.invalid>"), quote(name + " <release@example.invalid>"), 1)
    edits = {
        "internal/core/appinfo/appinfo.go": (old,),
        "internal/ui/shell/open.go": (old,),
        "internal/ui/shell/pptshow.go": (old + " 放映",),
        "internal/ui/shell/settings.go": ("~/资料库/" + old + "/备份",),
    }
    config_path.write_text(config_text, encoding="utf-8")
    for filename, literals in edits.items():
        path = root / filename
        content = path.read_text(encoding="utf-8")
        for literal in literals:
            content = content.replace(quote(literal), quote(literal.replace(old, name)))
        path.write_text(content, encoding="utf-8")


if __name__ == "__main__":
    main()
