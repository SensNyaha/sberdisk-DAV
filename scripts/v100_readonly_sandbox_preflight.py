#!/usr/bin/env python3
"""Read-only SberDisk sandbox/quote probe; logs no token or cloud filenames."""
import json
import os
import pathlib
import re
import subprocess
import urllib.parse

ROOT_NAME = os.environ.get("SBERDISK_PROBE_ROOT", "")
HOST = "https://apigw.sberdisk.ru"
TOKEN_FILE = pathlib.Path(os.environ.get("SBERDISK_AUDIT_TOKEN_FILE", ""))

def query(route, cookies):
    config = (
        'header = "Cookie: ' + cookies + '"\n'
        'header = "Language: ru"\n'
        'header = "Platform: web"\n'
        'header = "TimeZone: Europe/Moscow"\n'
        'header = "Origin: https://files.sberdisk.ru"\n'
        'header = "Referer: https://files.sberdisk.ru/"\n'
    )
    proc = subprocess.run(
        ["curl.exe", "--silent", "--show-error", "--max-time", "20",
         "--max-redirs", "0", "--max-filesize", "262144", "--request", "GET",
         "--config", "-", "--write-out", "\n%{http_code}", HOST + route],
        input=config.encode(), stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL, timeout=24
    )
    if proc.returncode:
        raise RuntimeError("read-only request failed")
    body, status = proc.stdout.rsplit(b"\n", 1)
    if status != b"200":
        raise RuntimeError("read-only HTTP status " + status.decode("ascii", "replace"))
    return json.loads(body)

def main():
    if not re.fullmatch(r"_go_sberdisk_rwtest_[A-Za-z0-9_]{8,80}", ROOT_NAME):
        raise SystemExit("V100_READONLY_INVALID_SANDBOX_SCOPE")
    if not TOKEN_FILE.is_file():
        raise SystemExit("V100_READONLY_NO_CREDENTIAL_FILE")
    data = json.loads(TOKEN_FILE.read_text(encoding="utf-8"))
    token = data.get("authorization") or data.get("Authorization")
    if not isinstance(token, str) or not re.fullmatch(r"[A-Za-z0-9._~-]+", token):
        raise SystemExit("V100_READONLY_INVALID_CREDENTIAL_FORMAT")
    session = data.get("api_session") or data.get("apiSession")
    cookies = "Authorization=" + token
    if isinstance(session, str) and re.fullmatch(r"[A-Za-z0-9._~-]+", session):
        cookies += "; api_session=" + session
    quote = query("/quote", cookies)
    used = quote.get("used", {}).get("bytes")
    total = quote.get("all", {}).get("bytes")
    if not isinstance(used, int) or not isinstance(total, int) or total <= 0 or not 0 <= used <= total:
        raise RuntimeError("quota schema invalid")
    print("V100_QUOTA_READONLY_PASS")
    print("QUOTA_AVAILABLE_BYTES", total - used)
    trash = quote.get("categories", {}).get("trash", {})
    if isinstance(trash, dict):
        trash_b = trash.get("bytes")
        if isinstance(trash_b, int) and trash_b >= 0:
            print("TRASH_REPORTED_BYTES", trash_b)
    names = []
    for page in range(1, 5):
        params = urllib.parse.urlencode({"cnt":100, "page":page, "parent":"/",
             "sort":"date","direction":"desc"})
        payload = query("/files?" + params, cookies)
        entries = payload.get("data", [])
        if not isinstance(entries, list):
            raise RuntimeError("files schema invalid")
        for entry in entries:
            if isinstance(entry, dict) and entry.get("name") == ROOT_NAME:
                names.append(entry)
        meta = payload.get("meta", {})
        if not isinstance(meta, dict) or page >= meta.get("last_page", 1):
            break
    if len(names) == 1 and names[0].get("isFolder") is True:
        print("V100_EXISTING_SANDBOX_FOUND_READONLY_PASS")
    elif not names:
        print("V100_EXISTING_SANDBOX_NOT_FOUND")
    else:
        print("V100_SANDBOX_AMBIGUOUS_FAIL_CLOSED")
        raise SystemExit(2)

if __name__ == "__main__":
    main()
