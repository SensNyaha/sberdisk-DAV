"""Read-only local status of a one-use large stock Transmission live test.

Reads the saved action metadata and the active Docker container's state,
journal counts and resource counters. Never touches token.json or SberDisk API.
"""

import argparse
from dataclasses import dataclass
import json
from pathlib import Path
import re
import subprocess
import sys


@dataclass(frozen=True)
class LiveStockProfile:
    container: str
    scope: str
    provider_bytes: int
    payload_limit: int
    base: str
    snapshot_dir: str
    clients: tuple[str, ...] = ("stock",)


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
        if name in events or not number.isdecimal():
            raise ValueError("invalid cgroup memory event")
        events[name] = int(number)
    required = ("max", "oom", "oom_kill")
    if any(name not in events for name in required):
        raise ValueError("incomplete cgroup memory events")
    return {name: events[name] for name in required}


def validate_action(action):
    name = action.get("container")
    scope = action.get("scope")
    if not isinstance(name, str):
        raise ValueError("unexpected test container")
    single = re.fullmatch(r"go-sberdisk-fresh(256|512|1024)-([a-f0-9]{16})", name)
    if single:
        size, nonce = single.groups()
        version, maximum = {"256": (142, 6_000_000_000), "512": (145, 12_000_000_000), "1024": (147, 24_000_000_000)}[size]
        expected = (int(size) << 20) - 37
        if scope != f"/_go_sberdisk_rwtest_v{version}large_{nonce}":
            raise ValueError("scope/container nonce mismatch")
        if action.get("expected_bytes") != expected or action.get("cumulative_payload_limit_bytes") != maximum:
            raise ValueError("unexpected test limits")
        if action.get("cloud_mutations") != "test-sandbox uploads only; no GC or permanent purge":
            raise ValueError("unexpected mutation policy")
        return LiveStockProfile(name, scope, expected, maximum, "/data/large-ordinary", "state")

    multi = re.fullmatch(r"go-sberdisk-(fresh384-multifile|two-stock-live)-([a-f0-9]{16})", name)
    if not multi:
        raise ValueError("unexpected test container")
    workload, nonce = multi.groups()
    if workload == "fresh384-multifile":
        scope_tag, base, clients = "148multifile", "/data/large-multifile", ("stock",)
        finals = {"files/large-bundle/alpha.bin": (160 << 20) - 37,
                  "files/large-bundle/nested/beta.bin": (224 << 20) + 53}
        maximum = 12_000_000_000
    else:
        scope_tag, base, clients = "149shared", "/data/shared-staging-stock", ("alpha.bin", "beta.bin")
        finals = {"files/alpha.bin": (112 << 20) + 17, "files/beta.bin": (120 << 20) - 29}
        maximum = 6_000_000_000
    if scope != f"/_go_sberdisk_rwtest_v{scope_tag}_{nonce}":
        raise ValueError("scope/container nonce mismatch")
    if action.get("exact_finals") != finals or action.get("payload_limit") != maximum:
        raise ValueError("unexpected test limits")
    if action.get("only_new_scope_writes") is not True or action.get("delete_or_purge") is not False:
        raise ValueError("unexpected mutation policy")
    return LiveStockProfile(name, scope, sum(finals.values()), maximum, base, "snapshot", clients)


def docker(*args):
    result = subprocess.run(["docker", *args], check=False,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                            timeout=20)
    if result.returncode != 0:
        raise RuntimeError("read-only Docker status unavailable")
    return result.stdout


def count_live_markers(run_docker, container, directory, *suffixes):
    # Preserve find's exit status. A missing directory cannot report zero markers.
    listing = run_docker("exec", container, "find", directory + "/.", "-maxdepth", "1",
                         "-type", "f", "-printf", "%f\\0")
    entries = listing.split(b"\0")
    return tuple(sum(name.endswith(suffix) for name in entries) for suffix in suffixes)


def record_progress(report, profile, read_log):
    progress = {client: read_log(f"{client}/stock.log") for client in profile.clients}
    if len(profile.clients) == 1:
        value = progress[profile.clients[0]]
        if value is not None or "transmission_progress_pct" not in report:
            report["transmission_progress_pct"] = value
    else:
        report["transmission_progress_pct_by_client"] = progress


def add_finished_snapshot(report, directory, result, profile):
    report["finished_controller_pass"] = result.get("passed")
    report["test_exit"] = result.get("exit")
    for key in ("helpers_terminal", "mount_absent", "peak_memory_bytes", "jwt_discarded"):
        if key in result:
            report[key] = result[key]
    if result.get("snapshot_copied") is not True:
        return
    snapshot = directory / profile.snapshot_dir

    def read_log(relative):
        path = snapshot / relative
        return parse_progress(last_bytes(path)) if path.is_file() else None

    record_progress(report, profile, read_log)
    ledger_path = snapshot / "state/transfer-budget.json"
    if ledger_path.is_file():
        report["ledger"] = parse_ledger(ledger_path.read_bytes(), profile.scope, profile.payload_limit)
    journal = snapshot / "journal"
    if journal.is_dir():
        report["source_or_final_upload_receipts"] = sum(p.is_file() for p in journal.glob("*.upload-owned"))
        report["sdk_pending_markers"] = sum(p.is_file() for p in journal.glob("*.pending"))


def monitor(action_path: Path):
    action = json.loads(action_path.read_bytes())
    profile = validate_action(action)
    name, base = profile.container, profile.base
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
    if type(state.get("OOMKilled")) is not bool:
        raise ValueError("missing Docker OOM status")
    report = {"container": name, "status": state.get("Status"),
              "runtime_source": source,
              "oom_killed": state["OOMKilled"],
              "expected_bytes": profile.provider_bytes}
    log = directory / "stock.log"
    if len(profile.clients) == 1 and log.is_file():
        report["transmission_progress_pct"] = parse_progress(last_bytes(log))
    if state.get("Status") == "running":
        def read_log(relative):
            try:
                return parse_progress(docker("exec", name, "tail", "-c", "4096", f"{base}/{relative}"))
            except RuntimeError:
                return None

        if report.get("transmission_progress_pct") is None:
            record_progress(report, profile, read_log)
        report["ledger"] = parse_ledger(
            docker("exec", name, "cat", f"{base}/state/transfer-budget.json"),
            profile.scope, profile.payload_limit)
        report["memory_events"] = parse_events(
            docker("exec", name, "cat", "/sys/fs/cgroup/memory.events"))
        mem = docker("exec", name, "cat", "/sys/fs/cgroup/memory.current")
        report["current_cgroup_memory_bytes"] = int(mem.strip())
        receipts, pending = count_live_markers(docker, name, f"{base}/journal",
                                               b".upload-owned", b".pending")
        report["source_or_final_upload_receipts"] = receipts
        report["sdk_pending_markers"] = pending
    elif state.get("Status") == "exited" and result_file.is_file():
        result = json.loads(result_file.read_bytes())
        add_finished_snapshot(report, directory, result, profile)
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--action", required=True, type=Path,
                        help="Exact action.json for a supported one-use Transmission trial")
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
