"""Bind a completed Linux race, vet and kernel FUSE run to an internal RC ZIP."""

import argparse
import json
from pathlib import Path
import re
import sys
import zipfile

from audit_offline_rc_build import audit, digest, regular, require
from package_offline_rc import SOURCE, verify


MEMORY_BYTES = 2 << 30
PHASES = ["ROOT_RACE_VET_PASS", "RCLONE_RACE_VET_PASS", "CHUNKFUSE_RACE_VET_PASS",
          "V1_OFFLINE_REGRESSION_AND_BUILD_PASS", "phase=completed exit=0"]
PACKAGE_REQUIREMENTS = {
    "root": {f"github.com/SensNyaha/sberdisk-DAV/{name}" for name in (
        "cmd/sberdisk", "cmd/sberdisk-chunkmerge", "cmd/sberdisk-fuse-crash-probe",
        "cmd/sberdisk-live-canary", "cmd/sberdisk-spool-canary", "internal/auth",
        "pkg/chunkfs", "pkg/chunkmerge", "pkg/sberdisk")},
    "rclone": {f"github.com/SensNyaha/sberdisk-DAV/integrations/rclone/{name}" for name in ("backend", "backendrw", "mockrw")},
    "chunkfuse": {"github.com/SensNyaha/sberdisk-DAV/integrations/chunkfuse"},
}
KERNEL_CASES = {
    "TestLargeOrdinaryStockKernelOffline",
    "TestV116StockTransmissionCrashResumeKernelFUSEOffline",
    "TestOrdinaryCompletionQueueSIGKILLSDKKernelFUSE",
    "TestLargeOrdinaryAutomaticLifecycleSDKKernel",
    "TestLargeLifecycleKeepsSourceProofAfterKernelReadFailure",
    "TestOrdinaryStockKernelProgressBetweenStagingTurns",
}


ROOT_NO_TEST_PACKAGES = {
    "github.com/SensNyaha/sberdisk-DAV/internal/filelock",
    "github.com/SensNyaha/sberdisk-DAV/internal/testtemp",
}


def race_stage(log, packages, required_cases=(), *, no_test_packages=None):
    lines = log.read_text(encoding="utf-8")
    require(not re.search(r"^\s*--- FAIL:|^FAIL(?:\s|$)", lines, re.MULTILINE),
            "failed Go race test: " + log.name)
    rows = re.findall(r"^ok\s+([^\s]+)\s+(\d+(?:\.\d+)?)s\s*$", lines, re.MULTILINE)
    results = dict(rows)
    require(len(rows) == len(results), "duplicate terminal package status: " + log.name)
    require(packages <= results.keys(), "missing terminal package status: " + log.name)
    if no_test_packages is not None:
        skipped = re.findall(r"^\?\s+(\S+)\s+\[no test files\]\s*$", lines, re.MULTILINE)
        require(len(skipped) == len(set(skipped)), "duplicate no-test package status: " + log.name)
        terminal_rows = re.findall(r"^(?:ok|\?)[ \t]+\S+[^\r\n]*$", lines, re.MULTILINE)
        require(set(results) == packages and set(skipped) == no_test_packages
                and len(terminal_rows) == len(results) + len(skipped),
                "unexpected or missing root package status: " + log.name)
    passed = set(re.findall(r"^--- PASS: (\w+) \(", lines, re.MULTILINE))
    require(set(required_cases) <= passed, "missing required kernel PASS: " + ", ".join(sorted(set(required_cases)-passed)))
    return dict(passed=len(re.findall(r"^\s*--- PASS:", lines, re.MULTILINE)),
                skipped=len(re.findall(r"^\s*--- SKIP:", lines, re.MULTILINE)),
                required_package_seconds={package: results[package] for package in sorted(packages)},
                sha256=digest(log))


def terminal_container(report):
    require(re.fullmatch(r"[a-f0-9]{64}", report["container_id"])
            and report["status"] == "exited" and report["running"] is False
            and type(report["exit_code"]) is int and report["exit_code"] == 0
            and report["oom_killed"] is False and report["network_mode"] == "none"
            and report["cpu_nanocores"] == 1_000_000_000
            and report["memory_bytes"] == report["memory_and_swap_bytes"] == MEMORY_BYTES
            and any(row["PathOnHost"] == row["PathInContainer"] == "/dev/fuse" for row in report["devices"]),
            "container did not prove terminal exit and the offline kernel profile")


def audit_regression(root, archive, archive_sha, runner_sha):
    require(root.is_dir() and not root.is_symlink(), "invalid regression root")
    runner = regular(root, "run.sh")
    require(re.fullmatch(r"[a-f0-9]{64}", runner_sha) and digest(runner) == runner_sha, "regression runner differs")
    require(regular(root, "exit").read_bytes() == b"0\n", "regression did not record terminal success")
    require(regular(root, "runner.log").read_text().splitlines() == PHASES, "regression phases incomplete or out of order")
    container = json.loads(regular(root, "container.json").read_bytes())
    terminal_container(container)
    require(regular(root, "go-version.txt").read_text().strip() == "go version go1.26.11 linux/amd64",
            "regression Go toolchain differs")
    require(regular(root, "gofmt.log").stat().st_size == 0, "gofmt reported unformatted files")

    stages = {}
    for stage, packages in PACKAGE_REQUIREMENTS.items():
        require(regular(root, stage+"-vet.log").stat().st_size == 0, "vet produced diagnostics: " + stage)
        stages[stage] = race_stage(regular(root, stage+"-race.log"), packages,
                                    KERNEL_CASES if stage == "chunkfuse" else (),
                                    no_test_packages=ROOT_NO_TEST_PACKAGES if stage == "root" else None)
    require(regular(root, "rc-build.log").read_text().splitlines()[-1] == "OFFLINE_RC_BUILD_PASS",
            "regression did not finish its rebuild")
    peak = int(regular(root, "memory.peak").read_text())
    require(peak > 0, "invalid regression memory peak")
    events = {}
    for line in regular(root, "memory.events").read_text().splitlines():
        name, count = line.split()
        require(name not in events and count.isdecimal(), "invalid regression memory events")
        events[name] = int(count)
    require(all(events.get(name) == 0 for name in ("oom", "oom_kill", "oom_group_kill")), "OOM or missing OOM counters")

    packaged = verify(archive)
    manifest = packaged["manifest"]
    source_sha = digest(regular(root, SOURCE))
    require(packaged["archive_sha256"] == archive_sha and manifest["files"][SOURCE] == source_sha,
            "RC ZIP and regression source differ")
    artifacts = audit(root/"rc-build")["artifacts"]
    require({name: manifest["files"][name] for name in artifacts} == artifacts, "RC ZIP differs from regression rebuild")
    return dict(passed=True, production_accepted=False, source_commit=manifest["source_commit"],
                source_sha256=source_sha, runner_sha256=runner_sha, archive_sha256=archive_sha,
                container_id=container["container_id"], memory_peak_bytes=peak, memory_events=events,
                race=stages, required_kernel_cases=sorted(KERNEL_CASES), matching_binaries=artifacts)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("archive", type=Path)
    parser.add_argument("--archive-sha256", required=True)
    parser.add_argument("--runner-sha256", required=True)
    args = parser.parse_args()
    try:
        result = audit_regression(args.root, args.archive, args.archive_sha256, args.runner_sha256)
    except (OSError, ValueError, IndexError, KeyError, TypeError, zipfile.BadZipFile) as exc:
        print("OFFLINE_REGRESSION_AUDIT_FAILED " + str(exc), file=sys.stderr)
        return 1
    print(json.dumps(result, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
