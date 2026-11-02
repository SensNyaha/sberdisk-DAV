#!/usr/bin/env python3
"""Extract public JS frontend HTTP call sites; no credentials or API requests."""
from pathlib import Path
import json
import re
import tempfile

BASE = Path(tempfile.gettempdir()) / "sberdisk-public-js-audit-20261102"
SRC = BASE / "main.6ed4179cf3027e1fb149.bundle.js"
METHOD = re.compile(r"\bKp\.(getRequest|postRequest|deleteRequest|putRequest|patchRequest|headRequest)\s*\(")
URL = re.compile(r"\burl\s*:\s*(\x60(?:\\.|[^\x60])*\x60|'(?:\\.|[^'])*'|\"(?:\\.|[^\"])*\"|[a-zA-Z_$][\w.$]*)")
text = SRC.read_text(encoding="utf8")

def call_arguments(start):
    depth=1
    quote=None
    esc=False
    for pos in range(start,min(len(text),start+10000)):
        ch=text[pos]
        if quote:
            if esc: esc=False
            elif ch=="\\": esc=True
            elif ch==quote: quote=None
        elif ch in "'\"\x60": quote=ch
        elif ch=="(": depth+=1
        elif ch==")":
            depth-=1
            if depth==0: return text[start:pos]
    return text[start:start+10000]

def field(src,key):
    m = re.search(r"(?:^|[,{])\s*"+re.escape(key)+r"\s*:",src)
    if not m: return ""
    value=src[m.end():]
    brace=bracket=paren=0
    quote=None
    esc=False
    for idx,ch in enumerate(value):
        if quote:
            if esc: esc=False
            elif ch=="\\": esc=True
            elif ch==quote: quote=None
            continue
        if ch in "'\"\x60":quote=ch;continue
        if ch=="{":brace+=1
        elif ch=="}":brace-=1
        elif ch=="[":bracket+=1
        elif ch=="]":bracket-=1
        elif ch=="(":paren+=1
        elif ch==")":paren-=1
        elif ch=="," and brace<=0 and bracket<=0 and paren<=0:
            return value[:idx].strip()
    return value[:1200].strip()

calls=[]
for m in METHOD.finditer(text):
    args=call_arguments(m.end())
    match=URL.search(args)
    if not match:continue
    item={"method":m.group(1).removesuffix("Request").upper(),
          "url_expr":match.group(1),
          "offset":m.start(),
          "query_expr":field(args,"queryParams")[:500],
          "body_expr":field(args,"body")[:700]}
    if item["url_expr"].startswith(chr(96)):
        mm=re.search(r"\$\{[^}]+\}(/[^\x60]+)",item["url_expr"])
        if mm: item["route"]=mm.group(1)
    calls.append(item)
print("TOTAL_KP_CALL_SITES",len(calls),"EXPLICIT_ROUTE",sum("route" in x for x in calls))
for x in calls:
    if "route" not in x:print("DYNAMIC_OR_FOREIGN",x["method"],x["url_expr"][:90], "at",x["offset"])
for x in calls:
    if not any(q in x.get("route","") for q in ("/files","/upload","/trash","/archive","/search","/share")):continue
    print("ROUTE",x["method"],x.get("route",x["url_expr"]), "QUERY",x["query_expr"][:220], "BODY",x["body_expr"][:340])
(BASE/"detailed_calls.json").write_text(json.dumps(calls,ensure_ascii=False,indent=2),encoding="utf8")
print("RESULT",BASE/"detailed_calls.json")
