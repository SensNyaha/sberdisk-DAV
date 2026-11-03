"""Public JS only: diagnose how the web UI lists its recycle bin."""
import pathlib,tempfile,re
root=pathlib.Path(tempfile.gettempdir())/"sberdisk-public-js-audit-20261102"
data=(root/"main.6ed4179cf3027e1fb149.bundle.js").read_text(encoding="utf-8")
for needle in ("Trash", "trash", "recycle", "isTrash", "TRASH", "deleted", "Deleted"):
 hits=list(re.finditer(re.escape(needle),data))
 print("TOKEN",needle,"OCCURRENCES",len(hits))
 emitted=0
 for m in hits:
  snippet=data[max(0,m.start()-175):m.end()+235]
  if needle not in ("Trash","trash") and emitted>12:break
  if any(x in snippet.lower() for x in ("file","parent","path","request","list","route","trash")):
   print("OFFSET",m.start(),"EXCERPT",re.sub(r"\s+"," ",snippet)[:430])
   emitted+=1
   if emitted>=18:break
