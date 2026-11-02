#!/usr/bin/env python3
"""Inspect public bundle contexts without executing JS or using authentication."""
from pathlib import Path
import tempfile, re, json

root=Path(tempfile.gettempdir())/"sberdisk-public-js-audit-20261102"
data=json.loads((root/"summary.json").read_text(encoding="utf8"))
needles=[
 "/upload/multisessions","/upload/session","/upload/file/",
 "/files/create","/files/rename/","/files/copy","/files/move","/files/delete",
 "/files/favorite","/files/share","/files/recent","/files/gallery",
 "/trash/restore","/trash/files/delete","/trash/delete",
 "/share/link/create","/share/link/check-password","/share/link/view",
 "/share/link/copy","/share/settings","/share/links",
 "/file/preview/","/file/poster/", "/search", "/collections", "/storage"
]
for needle in needles:
 print("\n===",needle)
 hits=0
 for item in data["assets"]:
  path=root/Path(item["path"]).name
  t=path.read_text(encoding="utf8",errors="replace")
  cursor=0
  while hits<4:
   idx=t.find(needle,cursor)
   if idx<0:break
   context=t[max(0,idx-230):min(len(t),idx+len(needle)+250)]
   context=re.sub(r"\s+"," ",context)
   print("FILE",item["path"],"OFFSET",idx,"CONTEXT",context)
   cursor=idx+len(needle)
   hits+=1
   if cursor>=len(t):break
 if not hits: print("NO_EXACT_LITERAL")
