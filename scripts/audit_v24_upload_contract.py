#!/usr/bin/env python3
"""Audit *redacted* browser HAR schemas without any network or secrets.

This does NOT infer undocumented API URLs. It only accounts for
methods/paths observed in committed redacted evidence. No raw HAR input.
"""
import argparse
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
SOURCES = (
    ROOT / "docs/perf/sberdisk-upload-schema-redacted.json",
    ROOT / "docs/perf/sberdisk-observed-write-schema-redacted.json",
)
KNOWN = {
    ("apigw.sberdisk.ru", "POST", "/files/create"),
    ("apigw.sberdisk.ru", "POST", "/files/rename/{id}"),
    ("apigw.sberdisk.ru", "POST", "/files/move"),
    ("apigw.sberdisk.ru", "POST", "/files/copy"),
    ("apigw.sberdisk.ru", "POST", "/files/delete"),
    ("upload.sberdisk.ru", "POST", "/upload/multisessions"),
    ("upload.sberdisk.ru", "POST", "/upload/file/{sessionId}"),
    ("download.sberdisk.ru", "GET", "/download/file/{id}"),
}
UNKNOWN = [
    "session_status_endpoint",
    "session_expiration_contract",
    "session_cancellation_endpoint",
    "session_idempotency_key_contract",
    "session_conflict_409_semantics",
    "session_reservation_visibility_in_files_listing",
]
HOST_BY_OPERATION = {
    "rename": "apigw.sberdisk.ru",
    "move": "apigw.sberdisk.ru",
    "copy": "apigw.sberdisk.ru",
    "delete": "apigw.sberdisk.ru",
}


def inspect(paths=SOURCES):
    observed = []
    for source in paths:
        if not source.name.endswith("-schema-redacted.json"):
            raise ValueError("only explicitly redacted schema files are allowed")
        data = json.loads(source.read_text(encoding="utf-8"))
        if data.get("format") != "sberdisk-redacted-write-schema-v1":
            raise ValueError("unexpected redacted schema format")
        for rec in data.get("records", []):
            method, endpoint = rec["method"], rec["endpoint"]
            host = rec.get("host") or HOST_BY_OPERATION.get(rec["operation"])
            if not host or (host, method, endpoint) not in KNOWN:
                raise ValueError("unknown endpoint or host in evidence (do not infer)")
            if not isinstance(rec.get("status"), int):
                raise ValueError("missing observed HTTP status")
            observed.append({
                "operation": rec["operation"],
                "host": host,
                "method": method,
                "endpoint": endpoint,
                "observedStatus": rec["status"],
                "evidence": "redacted_browser_har_shape",
            })
    return {
        "evidenceKind": "redacted_har_schema_only",
        "observations": sorted(observed, key=lambda r: (r["host"], r["endpoint"])),
        "unverifiedSessionCapabilities": UNKNOWN,
        "mayAutoRetryUncertainUpload": False,
        "mayAssume409EndsExistingSession": False,
        "mayAutoClearPendingJournal": False,
        "liveMutationsPerformed": False,
        "note": "Absence from available HAR is not proof an API endpoint does not exist.",
    }


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--check", action="store_true", help="fail if any session lifecycle capability is incorrectly claimed")
    args = p.parse_args()
    result = inspect()
    if args.check and (
        len(result["observations"]) != 8
        or len(result["unverifiedSessionCapabilities"]) != 6
        or result["mayAutoClearPendingJournal"]
    ):
        raise SystemExit("v24 unverified session contract gate FAILED")
    print(json.dumps(result, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
