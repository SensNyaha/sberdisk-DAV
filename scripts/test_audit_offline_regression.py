import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from audit_offline_rc_build import digest
from audit_offline_regression import KERNEL_CASES, MEMORY_BYTES, PACKAGE_REQUIREMENTS, PHASES, audit_regression


class OfflineRegressionAuditTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.archive = self.root/"candidate.zip"
        self.archive_sha = "a"*64
        self.put("run.sh", "sealed runner\n")
        self.runner_sha = digest(self.root/"run.sh")
        self.put("exit", "0\n")
        self.put("runner.log", "\n".join(PHASES)+"\n")
        self.put("go-version.txt", "go version go1.26.10 linux/amd64\n")
        self.put("gofmt.log", "")
        self.put("memory.peak", "2048\n")
        self.put("memory.events", "oom 0\noom_kill 0\noom_group_kill 0\n")
        self.put("rc-build.log", "OFFLINE_RC_BUILD_PASS\n")
        self.put("source.tar", "sealed source\n")
        self.container = dict(container_id="b"*64, status="exited", running=False, exit_code=0,
                              oom_killed=False, network_mode="none", cpu_nanocores=1_000_000_000,
                              memory_bytes=MEMORY_BYTES, memory_and_swap_bytes=MEMORY_BYTES,
                              devices=[dict(PathOnHost="/dev/fuse", PathInContainer="/dev/fuse")])
        self.put("container.json", json.dumps(self.container))
        for stage, packages in PACKAGE_REQUIREMENTS.items():
            cases = KERNEL_CASES if stage == "chunkfuse" else {"TestFixture"}
            log = [f"--- PASS: {case} (0.01s)" for case in sorted(cases)]
            log.extend(f"ok\t{package}\t10.234s" for package in sorted(packages))
            self.put(stage+"-race.log", "\n".join(log)+"\n")
            self.put(stage+"-vet.log", "")
        self.artifacts = {"bin/rclone": "c"*64}
        self.manifest = dict(files={"source.tar": digest(self.root/"source.tar"), **self.artifacts},
                             source_commit="d"*40)
        self.enterContext(patch("audit_offline_regression.audit", return_value=dict(artifacts=self.artifacts)))
        self.enterContext(patch("audit_offline_regression.verify",
                                return_value=dict(archive_sha256=self.archive_sha, manifest=self.manifest)))

    def put(self, path, content):
        (self.root/path).write_bytes(content.encode())

    def audit(self):
        return audit_regression(self.root, self.archive, self.archive_sha, self.runner_sha)

    def test_completed_kernel_suite_and_matching_archive(self):
        result = self.audit()
        self.assertTrue(result["passed"])
        self.assertFalse(result["production_accepted"])
        self.assertEqual(result["race"]["chunkfuse"]["passed"], len(KERNEL_CASES))
        self.assertEqual(result["matching_binaries"], self.artifacts)

    def test_refuses_a_kernel_skip_even_if_go_reports_package_success(self):
        log = (self.root/"chunkfuse-race.log").read_text()
        self.put("chunkfuse-race.log", log.replace("--- PASS: TestLargeOrdinaryAutomaticLifecycleSDKKernel",
                                                   "--- SKIP: TestLargeOrdinaryAutomaticLifecycleSDKKernel"))
        with self.assertRaisesRegex(ValueError, "missing required kernel PASS"):
            self.audit()

    def test_refuses_different_rebuild_or_unfinished_container(self):
        self.manifest["files"]["bin/rclone"] = "e"*64
        with self.assertRaisesRegex(ValueError, "differs from regression rebuild"):
            self.audit()
        self.put("container.json", json.dumps(dict(self.container, running=True)))
        with self.assertRaisesRegex(ValueError, "container did not prove terminal exit"):
            self.audit()
