import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import root_go


class RootGoTests(unittest.TestCase):
    def test_explicit_roots_and_exit_code(self):
        with patch("root_go.subprocess.run") as run:
            run.return_value.returncode = 17
            self.assertEqual(root_go.run("test", ("-race", "-count=1")), 17)
            run.assert_called_once_with(
                ["go", "test", "-race", "-count=1", "./cmd/...",
                 "./internal/...", "./pkg/..."],
                cwd=root_go.ROOT, check=False,
            )

    def test_reject_unsupported_action(self):
        with patch("root_go.subprocess.run") as run:
            with self.assertRaises(ValueError):
                root_go.run("build")
            run.assert_not_called()

    def test_cli_propagates_flags(self):
        with patch("sys.argv", ["root_go.py", "test", "-race", "-count=1"]), \
                patch("root_go.run", return_value=3) as run:
            self.assertEqual(root_go.main(), 3)
            run.assert_called_once_with("test", ["-race", "-count=1"])

    @unittest.skipUnless(shutil.which("go"), "Go toolchain unavailable")
    def test_private_artifact_package_never_discovered(self):
        # A disposable module, no real dist data and no provider credentials.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "go.mod").write_text("module example.test/scoped\n\ngo 1.20\n")
            for name in ("cmd/app", "internal/impl", "pkg/lib"):
                p = root / name
                p.mkdir(parents=True)
                (p / "file.go").write_text("package fixture\n")
            poison = root / "dist" / "private-artifact"
            poison.mkdir(parents=True)
            (poison / "broken.go").write_text("package broken\n")
            (poison / "other.go").write_text("package other\n")
            env = dict(os.environ, GOWORK="off", GOPROXY="off",
                       GOSUMDB="off", GOTOOLCHAIN="local")
            ordinary = subprocess.run(
                ["go", "list", "./..."], cwd=root, env=env,
                capture_output=True, text=True, timeout=30
            )
            self.assertNotEqual(ordinary.returncode, 0)
            self.assertIn("private-artifact", ordinary.stderr)
            # Exercise the actual wrapper command, capture its package output.
            real_run = subprocess.run
            calls = []

            def capture(command, **kwargs):
                result = real_run(command, **kwargs, env=env,
                                  capture_output=True, text=True, timeout=30)
                calls.append(result)
                return result

            with patch("root_go.subprocess.run", side_effect=capture):
                self.assertEqual(root_go.run("list", root=root), 0)
            self.assertEqual(set(calls[0].stdout.splitlines()), {
                "example.test/scoped/cmd/app",
                "example.test/scoped/internal/impl",
                "example.test/scoped/pkg/lib",
            })
            self.assertEqual(calls[0].stderr, "")


if __name__ == "__main__":
    unittest.main()
