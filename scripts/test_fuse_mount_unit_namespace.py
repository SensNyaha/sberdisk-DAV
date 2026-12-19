from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[1]
UNIT = ROOT / "deploy" / "systemd" / "sberdisk-mount.service"


class FuseMountUnitNamespaceTest(unittest.TestCase):
    def test_mount_is_not_hidden_from_host_consumers(self):
        unit = UNIT.read_text(encoding="utf-8")
        private_tmp = re.findall(r"(?m)^\s*PrivateTmp\s*=\s*(\w+)\s*$", unit)
        self.assertEqual(private_tmp, ["no"])
        self.assertIn("ReadWritePaths=/mnt/sberdisk", unit)


if __name__ == "__main__":
    unittest.main()
