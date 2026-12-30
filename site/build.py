from pathlib import Path
import shutil

import markdown

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / "site" / "src"
DIST = ROOT / "site" / "dist"
DOCS = ROOT / "docs"

PAGE_TEMPLATE = """<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{title} · gitcomm</title>
  <link rel="stylesheet" href="assets/style.css">
</head>
<body>
<main>
{content}
</main>
</body>
</html>
"""


def render(markdown_text, title):
    content = markdown.markdown(markdown_text, extensions=["fenced_code", "tables"])
    return PAGE_TEMPLATE.format(title=title, content=content)


def main():
    if DIST.exists():
        shutil.rmtree(DIST)
    (DIST / "assets").mkdir(parents=True)
    shutil.copy(SRC / "style.css", DIST / "assets" / "style.css")

    index_source = (SRC / "index.md").read_text(encoding="utf-8")
    (DIST / "index.md").write_text(index_source, encoding="utf-8")
    (DIST / "index.html").write_text(render(index_source, "Home"), encoding="utf-8")

    guide_sources = {}
    for name, title in (("user", "User guide"), ("developer", "Developer guide")):
        source = (DOCS / f"{name}.md").read_text(encoding="utf-8")
        guide_sources[name] = source
        (DIST / f"{name}.md").write_text(source, encoding="utf-8")
        (DIST / f"{name}.html").write_text(render(source, title), encoding="utf-8")

    llms = """# gitcomm documentation

- [Home](index.html)
- [User guide](user.html)
- [Developer guide](developer.html)

Markdown versions:
- [Home](index.md)
- [User guide](user.md)
- [Developer guide](developer.md)
"""
    (DIST / "llms.txt").write_text(llms, encoding="utf-8")

    full = "\n\n".join([index_source, guide_sources["user"], guide_sources["developer"]])
    (DIST / "llms-full.txt").write_text(full, encoding="utf-8")


if __name__ == "__main__":
    main()
