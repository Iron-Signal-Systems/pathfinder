#!/usr/bin/env python3
"""Check relative Markdown file/directory links in the tracked source tree."""
from pathlib import Path
import re
import subprocess
from urllib.parse import unquote, urlsplit

root = Path(__file__).resolve().parents[3]
tracked = subprocess.check_output(["git", "-C", str(root), "ls-files", "-z"]).decode().split("\0")
docs = [root / p for p in tracked if p.endswith(".md")]
broken = []
count = 0
for doc in docs:
    # Ignore fenced examples; check inline Markdown links/images (not anchors or external URLs).
    body = re.sub(r"(?ms)^\s*```[^\n]*\n.*?^\s*```[^\n]*$", "", doc.read_text())
    for match in re.finditer(r"\]\(([^)\s]+)\)", body):
        link = match.group(1)
        uri = urlsplit(link)
        if uri.scheme or uri.netloc or not uri.path or uri.path.startswith("/"):
            continue
        count += 1
        target = (doc.parent / unquote(uri.path)).resolve()
        if not target.is_relative_to(root) or not target.exists():
            broken.append(f"{doc.relative_to(root)}: {link}")
if broken:
    raise SystemExit("BROKEN DOC LINKS:\n" + "\n".join(broken))
print(f"DOC LINKS PASS: {len(docs)} files, {count} relative links")
