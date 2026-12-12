"""Verify the completed native 608 MiB shared-staging action on the VPS."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import runpy
import subprocess

from audit_native_one_owner_lifecycle import (
    HEX, integer, read, read_sealed_report, require, sha, verify_quota_preflight_reservation, verify_quota_snapshot,
)
from collect_native_one_owner_lifecycle import journal_bytes, terminal_state
from native_terminal_unit_proof import INVOCATION, verify_terminal_unit


QUOTA_HANDOFF_CONTROLLER = "05732056993724feb326a59e583ac6a3bead76b44c00a63766290bef39972d3a"
QUOTA_WINDOW_CONTROLLER = "edbc13e340eaf5dcde7f9ca3b80c0e301fbab808eca058cb47bb25fe0a1ed403"
QUOTA_HANDOFF_CONTROLLERS = {QUOTA_HANDOFF_CONTROLLER, QUOTA_WINDOW_CONTROLLER}
RETAINED_QUOTA_CONTROLLER = "7916da03f089ace7ee63ced6e3eadfe63800e84fa3070d8074ba4138a5dba8af"
RETAINED_QUOTA_REVIEW = "4e10acedf59aed9ec2a71cac3b284d871d340300f5c767d99435ad0bad723983"
REVIEWED_CONTROLLERS = {
    # Current sealed 608 MiB action built from 32554d2.
    "ff44906896451d322906beae828e6a2edbad2b4cf0c73575ec056ac64e6c4742",
    "c019c2e1c589f41938299c27e8f2bd8d064e54cabd1990a3facbff081fa9c1c5",
    "8a02fa10bf7d3b929e058e525860ea675a9898913bf013a9fee4784312874e69",
    "ce8c68d49c4d2388dc95ec7f947a3cd885611534aac599cb80db93f515843e4b",
    RETAINED_QUOTA_CONTROLLER,
} | QUOTA_HANDOFF_CONTROLLERS
EVENTS = {"low", "high", "max", "oom", "oom_kill", "oom_group_kill"}
MEMORY_SAMPLE_FIELDS = {"current_bytes", "anon_bytes", "file_bytes", "kernel_bytes", "shmem_bytes"}
PREFLIGHT_ATTEMPT = re.compile(r"preflight-attempt-[a-zA-Z0-9]{8}")


def load_controller(tools, action):
    runner = tools / "live-run.py"
    require(runner.is_file() and not runner.is_symlink()
            and action["controller_sha256"] in REVIEWED_CONTROLLERS
            and sha(runner) == action["controller_sha256"],
            "controller seal differs from the reviewed native bundle")
    # Only import the pinned controller. run_path does not invoke its main.
    return runpy.run_path(str(runner))


def verify_provider_preflight(preflight_path, action, handoff=None):
    preflight = read_sealed_report(preflight_path, action["preflight_sha256"])
    require(preflight["scope"] == action["scope"]
            and preflight["scope_absent"] is True and preflight["profile_reachable"] is True
            and integer(preflight["cloud_mutations"], 0, 0)
            and integer(preflight["available_bytes"], action["quota_minimum_bytes"], (1 << 63)-1),
            "live scope or quota proof differs")
    disposition = (handoff or {}).get("completed_quota") or (handoff or {}).get("accounted_failure")
    require(not action.get("quota_window_required") or disposition,
            "bound preflight needs the predecessor's exact available quota")
    if disposition:
        require(preflight["available_bytes"] == disposition["available_bytes"]
                and preflight["available_bytes"] - disposition["unresolved_bytes"] >= action["quota_minimum_bytes"],
                "fresh quota differs or lacks headroom for the unresolved predecessor")
    return preflight


def verify_quota_handoff(path, expected_sha):
    handoff = read_sealed_report(path, expected_sha)
    quota_fields = {"accounted_failure", "completed_quota"}
    require(len(quota_fields & handoff.keys()) <= 1 and set(handoff) - quota_fields == {
                "local_quota_window_clear", "unit", "invocation", "action_sha256", "controller_sha256"}
            and handoff["local_quota_window_clear"] is True
            and re.fullmatch(r"sberdav-one-owner-live1g-[0-9a-f]{16}\.service", handoff["unit"])
            and INVOCATION.fullmatch(handoff["invocation"])
            and HEX.fullmatch(handoff["action_sha256"]) and HEX.fullmatch(handoff["controller_sha256"]),
            "quota predecessor handoff differs")
    if "accounted_failure" in handoff:
        failure = handoff["accounted_failure"]
        require(set(failure) == {"review_sha256", "available_bytes", "unresolved_bytes"}
                and HEX.fullmatch(failure["review_sha256"])
                and integer(failure["available_bytes"], 1, (1 << 63)-1)
                and integer(failure["unresolved_bytes"], 0, 2 << 30),
                "failed quota disposition differs")
    if "completed_quota" in handoff:
        completed = handoff["completed_quota"]
        require(set(completed) == {"review_sha256", "inventory_sha256", "available_bytes", "unresolved_bytes"}
                and HEX.fullmatch(completed["review_sha256"]) and HEX.fullmatch(completed["inventory_sha256"])
                and integer(completed["available_bytes"], 1, (1 << 63)-1)
                and integer(completed["unresolved_bytes"], 0, 1 << 30),
                "completed quota disposition differs")
    return handoff


def read_admission_receipt(path, expected_sha, strict=False):
    receipt = read_sealed_report(path, expected_sha)
    fields = {"attempt", "handoff_sha256", "preflight_sha256"}
    if strict:
        fields.add("prepaid_sha256")
    require(set(receipt) == fields
            and PREFLIGHT_ATTEMPT.fullmatch(receipt["attempt"])
            and all(HEX.fullmatch(receipt[k]) for k in fields - {"attempt"}),
            "native quota admission receipt differs")
    return receipt


def verify_bound_preflight(parent, action):
    strict = action.get("quota_window_required", False)
    if action["controller_sha256"] == QUOTA_WINDOW_CONTROLLER:
        require(strict is True, "reviewed two-client actor requires the complete quota window")
    receipt = read_admission_receipt(parent / "quota-admission.json", action["quota_admission_sha256"], strict)
    require(receipt["preflight_sha256"] == action["preflight_sha256"]
            and receipt["handoff_sha256"] == action["quota_handoff_sha256"],
            "action does not use the same preflight attempt")
    if strict:
        verify_quota_preflight_reservation(parent / "preflight-prepaid.json", action["scope"], receipt["prepaid_sha256"])
    handoff = verify_quota_handoff(parent / "quota-handoff.json", action["quota_handoff_sha256"])
    return verify_provider_preflight(parent / "preflight.json", action, handoff)


def verify_inputs(parent, tools, action):
    runner = load_controller(tools, action)
    runner["verify_action"](action)
    require(not any(action.get(flag) for flag in ("prepared_only", "preflight_pending"))
            and action["parent"] == str(parent), "live action has not been sealed")
    binaries = action["binary_hashes"]
    require(set(binaries) == {"owner", "lifecycle.test"} and all(
        (tools / name).is_file() and not (tools / name).is_symlink()
        and HEX.fullmatch(digest) and sha(tools / name) == digest
        for name, digest in binaries.items()), "native binary seal differs")
    if action["controller_sha256"] in QUOTA_HANDOFF_CONTROLLERS:
        preflight = verify_bound_preflight(parent, action)
    else:
        require(not action.get("quota_window_required"), "bound quota requires a reviewed admission controller")
        preflight = verify_provider_preflight(parent / "preflight.json", action)
    if action["controller_sha256"] == RETAINED_QUOTA_CONTROLLER:
        require(action["prior_quota_sha256"] == RETAINED_QUOTA_REVIEW, "prior quota review seal differs")
        prior = read_sealed_report(parent / "prior-quota.json", RETAINED_QUOTA_REVIEW)
        runner["verify_prior_quota"](preflight, prior)
    return runner


def verify_shared_quota_window(parent, base, action, observed, controller):
    if not action.get("quota_window_required"):
        return
    before_path, after_path = base / "quota-before.json", base / "quota-after.json"
    before = read_sealed_report(before_path, controller["quota_before_sha256"])
    after = read_sealed_report(after_path, controller["quota_after_sha256"])
    preflight = read_sealed_report(parent / "preflight.json", action["preflight_sha256"])
    verify_quota_snapshot(before)
    verify_quota_snapshot(after)
    require(before["TotalBytes"] == after["TotalBytes"]
            and before["AvailableBytes"] == preflight["available_bytes"]
            and after["UsedBytes"] - before["UsedBytes"] == observed["quota_used_delta"],
            "shared staging recorded quota differs from admission or retained bytes")
    return after["AvailableBytes"]


def verify_result(controller, action, action_sha, observed):
    require(controller["pass_result"] is True and controller["mount_absent"] is True
            and integer(controller["test_exit"], 0, 0)
            and controller["action_sha256"] == action_sha
            and controller["source_commit"] == action["source_commit"]
            and all(controller[key] == value for key, value in observed.items()),
            "controller result differs from the terminal evidence")
    elapsed, peak = controller["elapsed_seconds"], controller["memory_peak_bytes"]
    require(type(elapsed) in (int, float)
            and observed["test_seconds"] <= elapsed <= action["runtime_seconds"]
            and integer(peak, 1, action["memory_max"]), "runtime or peak memory differs")
    events = controller["memory_events"]
    require(set(events) == EVENTS and all(integer(value, 0, (1 << 63)-1) for value in events.values())
            and all(events[key] == 0 for key in ("oom", "oom_kill", "oom_group_kill")),
            "memory events differ")
    sample = controller["sampled_cgroup_memory"]
    largest = sample["largest_current_sample"]
    require(integer(sample["samples"], 1, action["runtime_seconds"]+1)
            and set(largest) == MEMORY_SAMPLE_FIELDS
            and integer(largest["current_bytes"], 1, peak)
            and all(integer(value, 0, peak) for value in largest.values()),
            "memory sample differs")


def audit(parent, action_sha, invocation):
    require(parent.is_dir() and not parent.is_symlink() and HEX.fullmatch(action_sha),
            "invalid native state or action seal")
    action_path = parent / "action.json"
    action = read(action_path)
    require(sha(action_path) == action_sha, "action seal differs")
    scope = re.fullmatch(r"/_go_sberdisk_rwtest_shareden_([0-9a-f]{16})", action["scope"])
    require(scope, "wrong shared staging scope")
    suffix = scope[1]
    require(parent == Path("/var/lib/sberdav-shared-endurance-" + suffix + "-live"),
            "wrong native state directory")
    unit = "sberdav-shared-endurance-" + suffix + ".service"
    tools = Path("/var/lib/sberdav-shared-endurance-tools-" + suffix)
    base = parent / "shared-staging-stock"
    terminal_state(unit, base, invocation)
    runner = verify_inputs(parent, tools, action)
    controller_path = parent / "controller-result.json"
    controller = read(controller_path)
    log_path = parent / "live.log"
    require(log_path.is_file() and not log_path.is_symlink()
            and 0 < log_path.stat().st_size <= 16 << 20, "test log missing or oversized")
    log = log_path.read_bytes()
    log_sha = hashlib.sha256(log).hexdigest()
    observed = runner["verify_log"](log.decode("utf-8"))
    observed.update(runner["verify_plans"](base, observed))
    verify_result(controller, action, action_sha, observed)
    remaining = verify_shared_quota_window(parent, base, action, observed, controller)
    if remaining is not None:
        observed["final_available_bytes"] = remaining
    state = terminal_state(unit, base, invocation)
    terminal = verify_terminal_unit(state, journal_bytes(unit), unit, invocation, controller)
    require(terminal["success"] is True and read(controller_path) == controller
            and sha(log_path) == log_sha,
            "terminal invocation or result changed")
    return {**observed, **terminal, "passed": True, "action_sha256": action_sha,
            "log_sha256": log_sha, "controller_result_sha256": sha(controller_path),
            "memory_peak_bytes": controller["memory_peak_bytes"],
            "memory_events": controller["memory_events"], "mutation_authorized": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("parent", type=Path)
    parser.add_argument("--action-sha", required=True)
    parser.add_argument("--invocation", required=True)
    args = parser.parse_args()
    try:
        result = audit(args.parent, args.action_sha, args.invocation)
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"SHARED_STAGING_AUDIT_REFUSED: {type(exc).__name__}: {exc}\n")
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
