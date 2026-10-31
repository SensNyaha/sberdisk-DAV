#!/usr/bin/env python3
"""Extract ONLY payload field TYPES from local SberDisk HAR mutations.

No request URL/query values, IDs, data values, headers, cookies, raw body,
response body, filenames, or OIDC parameters are printed or saved.
This is an offline operator tool; raw HAR is secret and must never be committed.
"""
import argparse
import json
import re
from pathlib import Path
from urllib.parse import urlsplit

API_HOST = "apigw.sberdisk.ru"
UPLOAD_HOST = "upload.sberdisk.ru"
WRITE_TARGETS = {
    "/files/create": ("create_folder", 201),
    "/files/delete": ("delete", 200),
    "/files/move": ("move", 200),
    "/files/copy": ("copy", 200),
}
RENAMED = re.compile(r"^/files/rename/[0-9]+$")
UPLOADED = re.compile(r"^/upload/file/[A-Za-z0-9_-]+$")
SAFE_KEY = re.compile(r"^[A-Za-z_][A-Za-z0-9_]{0,63}$")
SKIP_KEYS = frozenset({"password", "authorization", "api_session", "access_token", "refresh_token", "cookie", "token", "secret"})
MAX_HAR = 128 * 1024 * 1024
MAX_BODY = 256 * 1024

def identify(raw):
    try:
        target = urlsplit(raw)
        if target.scheme != "https" or target.hostname not in (API_HOST, UPLOAD_HOST):
            return None
        if target.port not in (None, 443) or target.username or target.password:
            return None
    except (ValueError, TypeError):
        return None
    if target.hostname == API_HOST:
        if target.path in WRITE_TARGETS:
            operation, status = WRITE_TARGETS[target.path]
            return operation, target.path, status
        if RENAMED.fullmatch(target.path):
            return "rename", "/files/rename/{id}", 200
    if target.hostname == UPLOAD_HOST:
        if target.path == "/upload/multisessions":
            return "begin_upload", "/upload/multisessions", 200
        if UPLOADED.fullmatch(target.path):
            return "upload_file", "/upload/file/{sessionId}", 200
    return None

def field_names(mapping):
    return {
        key: value
        for key, value in mapping.items()
        if isinstance(key, str) and SAFE_KEY.fullmatch(key)
        and key.casefold() not in SKIP_KEYS
    }

def shape(value, depth=0):
    if depth >= 5:
        return "nested"
    if value is None: return "null"
    if isinstance(value, bool): return "boolean"
    if isinstance(value, (int, float)): return "number"
    if isinstance(value, str): return "string"
    if isinstance(value, list):
        if not value: return ["unknown"]
        # Types only; no element values, no copies of the original data.
        return [shape(value[0], depth+1)]
    if isinstance(value, dict):
        return {key: shape(v, depth+1) for key, v in sorted(field_names(value).items())}
    return "unknown"

def body_shape(container):
    if not isinstance(container, dict): return None
    text = container.get("text", "")
    if isinstance(text, str) and len(text) <= MAX_BODY:
        try:
            obj = json.loads(text)
            return shape(obj)
        except (ValueError, TypeError):
            pass
    params = container.get("params")
    if isinstance(params, list):
        safe = {}
        for param in params:
            if isinstance(param, dict):
                key = param.get("name")
                if isinstance(key, str) and SAFE_KEY.fullmatch(key) and key.casefold() not in SKIP_KEYS:
                    safe[key] = "form-field"
        if safe:
            return dict(sorted(safe.items()))
    return None

def summarize(data):
    records = []
    for entry in data.get("log", {}).get("entries", []):
        if not isinstance(entry, dict): continue
        req, resp = entry.get("request"), entry.get("response")
        if not isinstance(req, dict) or not isinstance(resp, dict): continue
        if req.get("method") != "POST": continue
        route = identify(req.get("url", ""))
        if not route: continue
        operation, endpoint, expected = route
        raw_mime = req.get("postData", {}).get("mimeType", "") if isinstance(req.get("postData"), dict) else ""
        mime = raw_mime.split(";", 1)[0].strip().lower() if isinstance(raw_mime, str) else ""
        if mime not in ("application/json", "multipart/form-data", "application/octet-stream", "application/x-www-form-urlencoded"):
            mime = "other/unknown"
        request_shape = body_shape(req.get("postData", {}))
        response_shape = body_shape(resp.get("content", {}))
        status = resp.get("status")
        if not isinstance(status, int): status = None
        records.append({
            "operation": operation,
            "method": "POST",
            "endpoint": endpoint,
            "status": status,
            "expected_status": expected,
            "request_mime": mime,
            "request_shape": request_shape,
            "response_shape": response_shape,
        })
    return records

def main():
    parser = argparse.ArgumentParser(description="Redacted offline SberDisk write API HAR schema extractor")
    parser.add_argument("har", type=Path, help="PRIVATE local .har file (never commit)")
    parser.add_argument("--out", type=Path, help="Safe schema-only JSON; omit for stdout")
    args = parser.parse_args()
    if args.har.stat().st_size > MAX_HAR:
        parser.error("HAR too large; first export a smaller set of requests")
    with args.har.open("r", encoding="utf-8-sig") as stream:
        data = json.load(stream)
    if not isinstance(data, dict):
        parser.error("Expected HAR JSON object")
    safe = {"format": "sberdisk-redacted-write-schema-v1", "records": summarize(data)}
    output = json.dumps(safe, indent=2, ensure_ascii=False) + "\n"
    if args.out:
        if args.out.resolve() == args.har.resolve():
            parser.error("Refusing to overwrite the original HAR")
        args.out.write_text(output, encoding="utf-8")
    else:
        print(output, end="")

if __name__ == "__main__":
    main()
