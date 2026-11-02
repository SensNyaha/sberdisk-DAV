#!/usr/bin/env python3
"""Read-only audit of PUBLIC sberdisk web JS assets. Never uses cookies/tokens."""
import hashlib
import html
import json
import re
import subprocess
import tempfile
import urllib.parse
from pathlib import Path

HOME = "https://files.sberdisk.ru/"
MAX_FILE = 16 * 1024 * 1024
MAX_TOTAL = 70 * 1024 * 1024
OUT = Path(tempfile.gettempdir()) / "sberdisk-public-js-audit-20261102"
OUT.mkdir(exist_ok=True)
def fetch(url):
    if urllib.parse.urlparse(url).hostname != "files.sberdisk.ru":
        raise ValueError("Out-of-scope URL: " + url)
    p = subprocess.run(
        ["curl.exe", "--fail", "--silent", "--show-error", "--max-time", "25",
         "--max-redirs", "0", "--max-filesize", str(MAX_FILE), url],
        check=True, capture_output=True)
    if len(p.stdout) > MAX_FILE:
        raise ValueError("Asset larger than maximum allowed")
    return p.stdout

raw_html = fetch(HOME).decode("utf-8", "replace")
paths = re.findall(r'<script\b[^>]*?\bsrc=["\']([^"\']+\.js)["\']', raw_html)
paths += ["/runtime-envs.js"]
paths = sorted(set(p for p in paths if urllib.parse.urlparse(urllib.parse.urljoin(HOME, p)).hostname == "files.sberdisk.ru"))
print("PUBLIC_SCRIPTS", len(paths))
total = 0
assets = []
for path in paths:
    url = urllib.parse.urljoin(HOME, html.unescape(path))
    try:
        body = fetch(url)
    except Exception as exc:
        print("FETCH_ERROR", url, type(exc).__name__, str(exc)[:150])
        continue
    total += len(body)
    if total > MAX_TOTAL:
        print("CUMULATIVE_LIMIT_REACHED", total)
        break
    name = Path(urllib.parse.urlparse(url).path).name
    target = OUT / name
    target.write_bytes(body)
    record = {"path": urllib.parse.urlparse(url).path, "bytes": len(body),
              "sha256": hashlib.sha256(body).hexdigest(),
              "source_map": bool(re.search(rb'sourceMappingURL=', body))}
    assets.append(record)
    print("ASSET", record["path"], record["bytes"], "sourcemap", record["source_map"])

# Extract syntactic candidates; a front-end literal is NOT proof a backend supports it.
path_rx = re.compile(r'/(?:files|file|folders|folder|shares|share|links|link|trash|users|user|upload|download|api|subscriptions|auth|profiles|search|storage|public|favorites|collections|settings|versions)[a-zA-Z0-9_/$:.{}?&=%-]{0,150}', re.I)
full_rx = re.compile(r'https?://[A-Za-z0-9.-]+(?:/[a-zA-Z0-9_./?&=%{}:$-]{0,180})?')
needle_rx = re.compile(r'(?:/files/|/folders/|uploadSession|createUpload|finishUpload|multipart|apigw\.sberdisk|uploadId|files/create|files/rename|files/copy|files/move|/files/delete)', re.I)
paths_found = {}
hosts_found = set()
samples = []
for a in assets:
    p = OUT / Path(a["path"]).name
    text = p.read_text(encoding="utf-8", errors="replace")
    for match in path_rx.finditer(text):
        key = match.group()
        if len(key) > 3:
            paths_found.setdefault(key, set()).add(a["path"])
    for match in full_rx.finditer(text):
        candidate = match.group()
        if len(candidate) < 190 and any(x in candidate for x in ["sberdisk", "sber.ru", "sberbank.ru"]):
            hosts_found.add(candidate)
    for m in needle_rx.finditer(text):
        if len(samples) >= 180:
            break
        ctx = text[max(0, m.start()-110):min(len(text), m.end()+160)]
        ctx = re.sub(r'\s+', ' ', ctx)
        samples.append({"file": a["path"], "term":m.group(), "context":ctx})
summary = {
    "base_url": HOME,
    "downloaded_bytes": total,
    "assets": assets,
    "path_candidates": [{"path": k, "files": sorted(v)} for k,v in sorted(paths_found.items()) if len(k) <= 150],
    "sber_hosts": sorted(hosts_found)[:250],
    "samples": samples
}
(OUT / "summary.json").write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf8")
print("TOTAL_BYTES", total)
print("PATH_CANDIDATES", len(paths_found))
for p in sorted(paths_found):
    if ("files" in p or "upload" in p or "download" in p) and len(p) < 130:
        print("ROUTE_CANDIDATE", p)
print("OUTPUT", OUT / "summary.json")
