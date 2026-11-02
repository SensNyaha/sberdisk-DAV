#!/usr/bin/env python3
"""Opt-in, read-only SberDisk probe. Secret stays local; no response values logged."""
import json
import os
import pathlib
import re
import subprocess
import sys

# Set SBERDISK_AUDIT_TOKEN_FILE locally. Do not put credentials or private
# host paths into the repository, and never send token values to stdout.
TOKEN = pathlib.Path(os.environ.get("SBERDISK_AUDIT_TOKEN_FILE", ""))
HOST = "https://apigw.sberdisk.ru"
READONLY = [
    "/quote",
    "/files?cnt=1&page=1&parent=%2F",
    "/files/favorite?cnt=1&page=1",
    "/files/recent?cnt=1&page=1",
    "/files/gallery?cnt=1&page=1",
    "/files/share?cnt=1&page=1"
]

def safe_shape(obj):
    if isinstance(obj,dict):
        return {"kind":"object", "keys": sorted([str(k) for k in obj.keys()])[:35],
                "types":{str(k):type(v).__name__ for k,v in obj.items() if k not in ("token","jwt","accessToken","sessionId","authorization")}}
    if isinstance(obj,list):
        return {"kind":"array","length":len(obj)}
    return {"kind":type(obj).__name__}

def main():
    if not TOKEN.is_file():print("TOKEN_FILE_MISSING");return 0
    data=json.loads(TOKEN.read_text(encoding="utf-8"))
    token=data.get("authorization") or data.get("Authorization")
    if not isinstance(token,str) or not re.fullmatch(r"[A-Za-z0-9._~-]+",token):
        print("UNUSABLE_TOKEN_FORMAT");return 0
    extra=data.get("api_session") or data.get("apiSession") or ""
    if extra and (not isinstance(extra,str) or not re.fullmatch(r"[A-Za-z0-9._~-]+",extra)):
        extra=""
    cookies="Authorization="+token+("; api_session="+extra if extra else "")
    for route in READONLY:
        url=HOST+route
        # Pass credential through stdin rather than command-line arguments,
        # environment, URL, disk or test logs. No redirects; TLS verified.
        config=('header = "Cookie: '+cookies+'"\n'
                'header = "Language: ru"\n'
                'header = "Platform: web"\n'
                'header = "TimeZone: Europe/Moscow"\n'
                'header = "Origin: https://files.sberdisk.ru"\n'
                'header = "Referer: https://files.sberdisk.ru/"\n'
                'header = "Content-Type: application/json"\n')
        result=subprocess.run([
            "curl.exe","--silent","--show-error","--max-time","15",
            "--max-filesize","262144","--max-redirs","0",
            "--request","GET","--config","-","--write-out","\\n%{http_code}",
            url],input=config.encode(),stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=20)
        output=result.stdout
        try:
            content,code=output.rsplit(b"\n",1)
            status=code.decode("ascii","replace")
        except ValueError:
            content=b""
            status="missing"
        print("GET",route.split("?")[0],"http",status,"bytes",len(content),"curl_exit",result.returncode)
        try:
            payload=json.loads(content)
            print("RESPONSE_SHAPE",json.dumps(safe_shape(payload),ensure_ascii=False))
            if isinstance(payload,dict) and status=="200":
                for section in ("meta","links","all","used","categories"):
                    value=payload.get(section)
                    if isinstance(value,dict):print("NESTED_KEYS",section,sorted(value.keys())[:35])
                entries=payload.get("data")
                if isinstance(entries,list) and entries and isinstance(entries[0],dict):
                    print("FILE_FIELD_NAMES_ONLY",sorted(entries[0].keys())[:50])
            if isinstance(payload,dict) and status not in ("200","206"):
                code_value=str(payload.get("code",""))
                if re.fullmatch(r"[A-Za-z0-9_.-]{1,80}",code_value):
                    print("ERROR_CODE",code_value,"CODE_ID",payload.get("codeId"))
        except (ValueError,UnicodeError):
            print("RESPONSE_NOT_JSON")
        # No raw error / body output: those could contain secrets or personal data.
    return 0

if __name__=="__main__":sys.exit(main())
