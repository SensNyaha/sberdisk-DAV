#!/usr/bin/env python3
"""Offline fail-closed check: prebuilt Compose cannot rebuild or pull.

The service's security and runtime properties must exactly match
the already audited build-template Compose file. No secrets are read.
"""
import json
import pathlib
import subprocess
import sys

ROOT=pathlib.Path(__file__).resolve().parents[1]
BASENAME=ROOT/"deploy/ro-webdav/compose.yaml"
PREBUILT=ROOT/"deploy/ro-webdav/compose.prebuilt.yaml"
EXPECTED_IMAGE="sberdisk-ro-webdav:v35-config-verified"

def load_service(path):
    p=subprocess.run(["docker","compose","-f",str(path),"config","--format","json"],
                     capture_output=True,text=True,timeout=30,check=False)
    if p.returncode:
        raise RuntimeError("Docker Compose validation failed")
    obj=json.loads(p.stdout)
    if set(obj.get("services",{}))!={"sberdisk-ro-webdav"}:
        raise ValueError("unknown Compose service")
    return obj["services"]["sberdisk-ro-webdav"]

def inspect(pre,standard):
    problems=[]
    if "build" in pre:problems.append("remote Go build forbidden")
    if pre.get("pull_policy")!="never":problems.append("registry pulls forbidden")
    if pre.get("image")!=EXPECTED_IMAGE:problems.append("unverified image reference")
    if "build" not in standard:problems.append("baseline Compose build entry missing")
    irrelevant={"image","build","pull_policy"}
    a={k:v for k,v in pre.items() if k not in irrelevant}
    b={k:v for k,v in standard.items() if k not in irrelevant}
    if a!=b:problems.append("prebuilt deployment security differs from baseline")
    # Also require all independent security guarantees, not only equality.
    try:
        import check_v35_ro_deploy
        problems+=check_v35_ro_deploy.check_service(pre)
    except ImportError:
        problems.append("baseline security audit unavailable")
    return problems

def main():
    try:
        base=load_service(BASENAME)
        pre=load_service(PREBUILT)
        problems=inspect(pre,base)
    except (OSError,ValueError,RuntimeError,subprocess.TimeoutExpired):
        print("V37_PREBUILT_COMPOSE_AUDIT_ERROR",file=sys.stderr)
        return 2
    if problems:
        for reason in problems:print("V37_FAIL",reason,file=sys.stderr)
        return 1
    print("V37_PREBUILT_COMPOSE_MATCHES_HARDENED_ROOTLESS_BASELINE_PASS")
    return 0

if __name__=="__main__":
    raise SystemExit(main())
