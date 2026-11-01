#!/usr/bin/env python3
"""Fail-closed audit of *staged*, localhost-only RO WebDAV Compose.

Runs docker compose config, but never starts a container, reads credentials,
tests a network connection, or prints private paths and values.
"""
import argparse
import json
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
COMPOSE = ROOT / "deploy/ro-webdav/compose.yaml"
CONFIG = ROOT / "deploy/ro-webdav/config/rclone.conf"
REQUIRED_SECRETS = {
    "/run/secrets/sberdisk-token.json",
    "/run/secrets/htpasswd",
}
REQUIRED_BINDS = REQUIRED_SECRETS | {"/etc/sberdisk/rclone.conf"}


def check_service(service):
    errors = []
    def require(ok, reason):
        if not ok:
            errors.append(reason)
    ports = service.get("ports", [])
    require(len(ports) == 1 and ports[0].get("host_ip") == "127.0.0.1"
            and ports[0].get("target") == 8686 and ports[0].get("protocol") == "tcp",
            "service port must be published only on 127.0.0.1:8686")
    require(service.get("read_only") is True, "container root must be read-only")
    require(service.get("user") == "65532:65532", "container must run as UID/GID 65532")
    require(service.get("init") is True, "PID 1 init is required")
    require("ALL" in service.get("cap_drop", []), "all Linux capabilities must be dropped")
    require("no-new-privileges:true" in service.get("security_opt", []),
            "no-new-privileges is mandatory")
    require(float(service.get("cpus", 99)) <= 1.5, "CPU limit exceeded")
    require(int(service.get("mem_limit", 0)) <= 1258291200 and
            int(service.get("mem_limit", 0)) > 0, "memory limit missing or exceeded")
    require(int(service.get("pids_limit", 0)) <= 128 and
            int(service.get("pids_limit", 0)) > 0, "PID limit missing or exceeded")
    require("privileged" not in service or service["privileged"] is False,
            "privileged container forbidden")
    require(not service.get("devices"), "FUSE devices forbidden for RO gateway")
    mounts = service.get("volumes", [])
    require({m.get("target") for m in mounts} == REQUIRED_BINDS,
            "exactly three private/config read-only bind mounts are required")
    for mount in mounts:
        require(mount.get("type") == "bind" and mount.get("read_only") is True
                and mount.get("bind", {}).get("create_host_path") is False,
                "bind mount must be read-only without automatic host path creation")
    health = service.get("healthcheck", {}).get("test", [])
    require(isinstance(health, list) and
            "/usr/local/bin/sberdisk-rocheck" in health and "-read-cloud" in health
            and "-token-file" in health, "GET-only healthcheck required")
    env = service.get("environment", {})
    require(not any("TOKEN" in name or "PASSWORD" in name or "AUTH" in name
                    for name in env), "credentials must not be provided through environment")
    return errors


def audit():
    proc = subprocess.run(
        ["docker", "compose", "-f", str(COMPOSE), "config", "--format", "json"],
        capture_output=True, text=True, check=False, timeout=30,
    )
    if proc.returncode:
        raise RuntimeError("Docker Compose rendering failed (output suppressed)")
    config = json.loads(proc.stdout)
    services = config.get("services", {})
    if set(services) != {"sberdisk-ro-webdav"}:
        return ["unexpected service definition"]
    errors = check_service(services["sberdisk-ro-webdav"])
    text = CONFIG.read_text(encoding="utf-8")
    require = lambda ok, reason: errors.append(reason) if not ok else None
    require("type = sberdisk" in text and "token_file = /run/secrets/sberdisk-token.json" in text,
            "read-only backend configuration missing")
    require("insecure_skip_verify = false" in text,
            "TLS identity verification must not be disabled")
    require("type = sberdisk_rw_test" not in text, "RW backend forbidden")
    dockerfile = (COMPOSE.parent / "Dockerfile").read_text(encoding="utf-8")
    require("RUN --network=none" in dockerfile and "GOPROXY=off" in dockerfile,
            "network-isolated Go compilation missing")
    entrypoint = (COMPOSE.parent / "entrypoint.sh").read_text(encoding="utf-8")
    require("--read-only" in entrypoint and "--htpasswd" in entrypoint
            and "--vfs-cache-mode off" in entrypoint,
            "WebDAV entrypoint must enforce authentication and RO mode")
    return errors


def main():
    parser = argparse.ArgumentParser()
    parser.parse_args()
    try:
        failures = audit()
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired) as exc:
        print("V35_RO_DEPLOY_AUDIT_ERROR", type(exc).__name__, file=sys.stderr)
        return 2
    if failures:
        for message in failures:
            print("FAIL:", message, file=sys.stderr)
        return 1
    print("V35_RO_DEPLOY_COMPOSE_STATIC_GATE_PASS")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
