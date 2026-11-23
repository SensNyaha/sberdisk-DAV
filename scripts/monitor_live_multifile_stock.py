"""Strictly read-only status monitor for the v148 two-file live stock trial.

Reports confirmed counts and runtime status, never infers final acceptance
from torrent progress or callback. It does not read tokens or change Docker.
"""
import argparse
import json
from pathlib import Path
import re
import subprocess
import sys

from monitor_live_large_stock import parse_events, parse_ledger, parse_progress, last_bytes

BASE = "/data/large-multifile"
MAX = 12_000_000_000
EXPECTED = {
    "files/large-bundle/alpha.bin": (160 << 20) - 37,
    "files/large-bundle/nested/beta.bin": (224 << 20) + 53,
}
BUILD = "41f1e6f176a05147d3f5fc09bc10a423fd2036a9"


def validate_action(action):
    name = action.get("container")
    match = re.fullmatch(r"go-sberdisk-fresh384-multifile-([a-f0-9]{16})", name) if isinstance(name, str) else None
    if not match:
        raise ValueError("unrecognized multifile container")
    scope = "/_go_sberdisk_rwtest_v148multifile_" + match[1]
    if action.get("scope") != scope or action.get("volume") != name + "-data":
        raise ValueError("scope or volume mismatch")
    if action.get("exact_finals") != EXPECTED or action.get("payload_limit") != MAX:
        raise ValueError("expected files or provider transfer limit mismatch")
    if action.get("block_bytes") != 2 << 20 or action.get("stage_bytes_per_file") != 96 << 20:
        raise ValueError("unexpected block or per-file staging budget")
    if action.get("total_stage_bytes") != 192 << 20 or action.get("memory_limit") != 2 << 30:
        raise ValueError("unexpected total memory or staging budget")
    if action.get("cpus") != 2 or action.get("only_new_scope_writes") is not True:
        raise ValueError("unreviewed workload parameters")
    if action.get("delete_or_purge") is not False or action.get("prior_single_file_outcome_preserved") is not True:
        raise ValueError("unreviewed cloud mutation policy")
    build = action.get("build")
    if not isinstance(build, dict) or build.get("commit") != BUILD:
        raise ValueError("unrecognized pinned build")
    return name, scope


def docker(*args):
    proc = subprocess.run(["docker", *args], capture_output=True, timeout=25, check=False)
    if proc.returncode != 0:
        raise RuntimeError("read-only Docker observation unavailable")
    return proc.stdout


def numbers(raw, count):
    values = raw.decode("ascii").split()
    if len(values) != count or any(not n.isdecimal() for n in values):
        raise ValueError("unexpected durable journal counters")
    return tuple(int(n) for n in values)


def inspect(action_path):
    action = json.loads(action_path.read_bytes())
    name, scope = validate_action(action)
    folder = action_path.parent
    result_path = folder / "result.json"
    try:
        state = json.loads(docker("inspect", "--format", "{{json .State}}", name))
        source = "docker"
    except RuntimeError:
        if not result_path.is_file():
            raise
        result = json.loads(result_path.read_bytes())
        if result.get("runtime") != "exited" or type(result.get("oom")) is not bool:
            raise
        state = {"Status": "exited", "OOMKilled": result["oom"]}
        source = "retained_controller"
    report = {
        "container": name, "runtime_source": source,
        "status": state.get("Status"), "oom_killed": bool(state.get("OOMKilled")),
        "expected_files": 2, "expected_final_bytes": sum(EXPECTED.values()),
        "controller_passed": None,
    }
    text = last_bytes(folder / "stock.log", 8192) if (folder / "stock.log").is_file() else b""
    report["torrent_callback_entered"] = b"LARGE_MULTIFILE_STOCK_CALLBACK_ENTERED" in text
    report["transmission_progress_pct"] = parse_progress(text)
    if report["status"] == "running":
        live = BASE
        report["ledger"] = parse_ledger(
            docker("exec", name, "cat", live + "/state/transfer-budget.json"), scope, MAX)
        report["memory_events"] = parse_events(docker("exec", name, "cat", "/sys/fs/cgroup/memory.events"))
        report["current_cgroup_memory_bytes"] = int(
            docker("exec", name, "cat", "/sys/fs/cgroup/memory.current").strip())
        if not (0 <= report["current_cgroup_memory_bytes"] <= action["memory_limit"]):
            raise ValueError("cgroup memory exceeded test limit")
        counts = docker(
            "exec", name, "sh", "-c",
            "find /data/large-multifile/journal -maxdepth 1 -type f -name '*.upload-owned' | wc -l; "
            "find /data/large-multifile/journal -maxdepth 1 -type f -name '*.pending' | wc -l; "
            "find /data/large-multifile/queue -maxdepth 1 -type f -name '*.job' | wc -l",
        )
        report["owned_upload_receipts"], report["sdk_pending_markers"], report["queue_jobs"] = numbers(counts, 3)
        # The queue's original job is removed after successful owner-side
        # completion, while the parent stock test is still checking the
        # published final. Zero is a valid drained queue, not acceptance.
        report["queue_drained"] = report["queue_jobs"] == 0
        if report["sdk_pending_markers"] > 2 or report["queue_jobs"] not in (0, 1):
            raise ValueError("unexpected queue or SDK pending markers")
    elif report["status"] == "exited" and result_path.is_file():
        finished = json.loads(result_path.read_bytes())
        report["controller_passed"] = finished.get("passed") is True
        report["test_exit"] = finished.get("exit")
        for field in ("helpers_terminal", "mount_absent", "jwt_discarded", "peak_memory_bytes", "source_objects", "final_bytes", "exact_finals", "cold_ranges"):
            if field in finished:
                report[field] = finished[field]
        if finished.get("snapshot_copied") is True:
            snapshot = folder / "snapshot"
            ledger_path = snapshot / "state/transfer-budget.json"
            if ledger_path.is_file():
                report["ledger"] = parse_ledger(ledger_path.read_bytes(), scope, MAX)
            journal = snapshot / "journal"
            if journal.is_dir():
                report["owned_upload_receipts"] = len(list(journal.glob("*.upload-owned")))
                report["sdk_pending_markers"] = len(list(journal.glob("*.pending")))
        if report["controller_passed"] and (
            report.get("test_exit") != 0
            or finished.get("snapshot_copied") is not True
            or report.get("helpers_terminal") is not True
            or report.get("mount_absent") is not True
            or report.get("jwt_discarded") is not True
            or state.get("OOMKilled") is not False
            or not isinstance(report.get("peak_memory_bytes"), int)
            or not 0 < report["peak_memory_bytes"] <= action["memory_limit"]
            or report.get("final_bytes") != sum(EXPECTED.values())
            or report.get("exact_finals") is not True
            or report.get("cold_ranges") != 6
            or report.get("sdk_pending_markers") != 0
            or type(report.get("source_objects")) is not int
            or report["source_objects"] <= 0
            or report.get("owned_upload_receipts") != report["source_objects"] + 2
        ):
            raise ValueError("inconsistent claimed final acceptance")
    else:
        raise RuntimeError("unrecognized or incomplete provider trial runtime")
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--action", type=Path, required=True)
    args = parser.parse_args()
    try:
        report = inspect(args.action)
    except (OSError, ValueError, RuntimeError, json.JSONDecodeError, subprocess.TimeoutExpired) as e:
        print("MULTIFILE_READONLY_MONITOR_STOP: " + type(e).__name__, file=sys.stderr)
        return 1
    print(json.dumps(report, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
