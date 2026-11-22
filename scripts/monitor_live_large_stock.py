"""Read-only local status of a one-use large stock Transmission live test.

Reads the saved action metadata and the active Docker container's state,
journal counts and resource counters. Never touches token.json or SberDisk API.
"""

import argparse
import json
from pathlib import Path
import re
import subprocess
import sys


def parse_progress(raw: bytes):
    matches = re.findall(rb"Progress:\s*([0-9]+(?:\.[0-9]+)?)%", raw)
    if not matches:
        return None
    value = float(matches[-1])
    if not 0 <= value <= 100:
        raise ValueError("invalid Transmission progress")
    return value


def last_bytes(path: Path, limit: int = 32768):
    with path.open("rb") as inp:
        inp.seek(0, 2)
        inp.seek(max(0, inp.tell() - limit))
        return inp.read()


def parse_ledger(raw: bytes, expected_scope: str, maximum: int):
    ledger = json.loads(raw)
    if ledger.get("Scope") != expected_scope:
        raise ValueError("transfer ledger scope mismatch")
    if ledger.get("MaximumBytes") != maximum:
        raise ValueError("transfer ledger maximum mismatch")
    reserved = ledger.get("ReservedBytes")
    operations = ledger.get("AttemptedOps")
    if type(reserved) is not int or type(operations) is not int or not (0 <= reserved <= maximum) or operations < 0:
        raise ValueError("invalid cumulative ledger")
    return {"reserved_bytes": reserved, "maximum_bytes": maximum,
            "attempted_ops": operations, "remaining_bytes": maximum-reserved}


def parse_events(raw: bytes):
    events = {}
    for line in raw.decode("ascii").splitlines():
        name, number = line.split()
        events[name] = int(number)
    return {k: events.get(k, 0) for k in ("max", "oom", "oom_kill")}


def validate_action(action):
    name = action.get("container")
    scope = action.get("scope")
    container = re.fullmatch(r"go-sberdisk-fresh(256|512|1024)-([a-f0-9]{16})", name) if isinstance(name, str) else None
    if container is None:
        raise ValueError("unexpected test container")
    size, nonce = container.groups()
    version, maximum = {"256": (142, 6_000_000_000), "512": (145, 12_000_000_000), "1024": (147, 24_000_000_000)}[size]
    if scope != f"/_go_sberdisk_rwtest_v{version}large_{nonce}":
        raise ValueError("scope/container nonce mismatch")
    if action.get("expected_bytes") != (int(size) << 20) - 37 or action.get("cumulative_payload_limit_bytes") != maximum:
        raise ValueError("unexpected test limits")
    if action.get("cloud_mutations") != "test-sandbox uploads only; no GC or permanent purge":
        raise ValueError("unexpected mutation policy")
    return name, scope


def docker(*args):
    result = subprocess.run(["docker", *args], check=False,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                            timeout=20)
    if result.returncode != 0:
        raise RuntimeError("read-only Docker status unavailable")
    return result.stdout


def add_finished_snapshot(report, directory, result, scope, maximum):
    report["finished_controller_pass"] = result.get("passed")
    report["test_exit"] = result.get("exit")
    for key in ("helpers_terminal", "mount_absent", "peak_memory_bytes", "jwt_discarded"):
        if key in result:
            report[key] = result[key]
    if result.get("snapshot_copied") is not True:
        return
    snapshot = directory / "state"
    progress_log = snapshot / "stock/stock.log"
    if progress_log.is_file():
        report["transmission_progress_pct"] = parse_progress(last_bytes(progress_log))
    ledger_path = snapshot / "state/transfer-budget.json"
    if ledger_path.is_file():
        report["ledger"] = parse_ledger(ledger_path.read_bytes(), scope, maximum)
    journal = snapshot / "journal"
    if journal.is_dir():
        report["source_or_final_upload_receipts"] = sum(p.is_file() for p in journal.glob("*.upload-owned"))
        report["sdk_pending_markers"] = sum(p.is_file() for p in journal.glob("*.pending"))


def monitor(action_path: Path):
    action = json.loads(action_path.read_bytes())
    name, scope = validate_action(action)
    directory = action_path.parent
    result_file = directory / "result.json"
    source = "docker"
    try:
        state = json.loads(docker("inspect", "--format", "{{json .State}}", name))
    except (OSError, RuntimeError, subprocess.TimeoutExpired):
        if not result_file.is_file():
            raise
        result = json.loads(result_file.read_bytes())
        if result.get("runtime") != "exited" or type(result.get("oom")) is not bool:
            raise
        state = {"Status": "exited", "OOMKilled": result["oom"]}
        source = "retained_controller"
    report = {"container": name, "status": state.get("Status"),
              "runtime_source": source,
              "oom_killed": bool(state.get("OOMKilled")),
              "expected_bytes": action["expected_bytes"]}
    log = directory / "stock.log"
    if log.is_file():
        report["transmission_progress_pct"] = parse_progress(last_bytes(log))
    if state.get("Status") == "running":
        if report.get("transmission_progress_pct") is None:
            # Transmission writes its carriage-return progress to the
            # container's private stock.log, not the outer go-test log.
            try:
                raw_progress = docker("exec", name, "tail", "-c", "4096",
                                      "/data/large-ordinary/stock/stock.log")
                report["transmission_progress_pct"] = parse_progress(raw_progress)
            except RuntimeError:
                report["transmission_progress_pct"] = None
        report["ledger"] = parse_ledger(
            docker("exec", name, "cat", "/data/large-ordinary/state/transfer-budget.json"),
            scope, action["cumulative_payload_limit_bytes"])
        report["memory_events"] = parse_events(
            docker("exec", name, "cat", "/sys/fs/cgroup/memory.events"))
        mem = docker("exec", name, "cat", "/sys/fs/cgroup/memory.current")
        report["current_cgroup_memory_bytes"] = int(mem.strip())
        listing = docker("exec", name, "sh", "-c",
                         "find /data/large-ordinary/journal -maxdepth 1 -type f "
                         "-name '*.upload-owned' | wc -l; "
                         "find /data/large-ordinary/journal -maxdepth 1 -type f "
                         "-name '*.pending' | wc -l")
        counts = listing.decode("ascii").split()
        if len(counts) != 2:
            raise RuntimeError("unexpected journal counts")
        report["source_or_final_upload_receipts"] = int(counts[0])
        report["sdk_pending_markers"] = int(counts[1])
    elif state.get("Status") == "exited" and result_file.is_file():
        result = json.loads(result_file.read_bytes())
        add_finished_snapshot(report, directory, result, scope,
                              action["cumulative_payload_limit_bytes"])
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--action", required=True, type=Path,
                        help="Exact action.json for a one-use 256 MiB, 512 MiB or 1 GiB trial")
    args = parser.parse_args()
    try:
        print(json.dumps(monitor(args.action), indent=2, sort_keys=True))
    except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as exc:
        print("LARGE_STOCK_READONLY_MONITOR_STOP: " + type(exc).__name__,
              file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
