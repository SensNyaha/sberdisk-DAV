"""Static guard for the native mTLS credential watcher and mount units."""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]
UNITS = ROOT / "deploy" / "systemd"
TOKEN = "/run/sberdav-credentials/token.json"


def read_unit(name):
    sections = {}
    section = None
    for raw in (UNITS / name).read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("[") and line.endswith("]"):
            section = line[1:-1]
            sections.setdefault(section, {})
            continue
        if section is None or "=" not in line:
            raise AssertionError(f"malformed unit line in {name}: {line!r}")
        key, value = line.split("=", 1)
        sections.setdefault(section, {}).setdefault(key, []).append(value)
    return sections


def one(unit, section, key):
    values = unit.get(section, {}).get(key, [])
    if len(values) != 1:
        raise AssertionError(f"expected one [{section}] {key}, got {values!r}")
    return values[0]


class NativeAuthServiceUnitTests(unittest.TestCase):
    def test_watcher_uses_private_load_credentials_and_tmpfs_token(self):
        unit = read_unit("sberdav-auth-watch.service")
        service = unit["Service"]
        self.assertEqual(one(unit, "Service", "User"), "sberdav")
        self.assertEqual(one(unit, "Service", "Group"), "sberdav")
        self.assertEqual(one(unit, "Service", "EnvironmentFile"), "/etc/sberdav/auth-watch.env")
        self.assertNotIn("Environment", service)
        self.assertEqual(set(service["LoadCredential"]), {
            "agent-ca.pem:/etc/sberdav/pki/agent-ca.pem",
            "client.pem:/etc/sberdav/pki/client.pem",
            "client-key.pem:/etc/sberdav/pki/client-key.pem",
        })
        command = one(unit, "Service", "ExecStart").split()
        self.assertEqual(command[:3], ["/usr/local/bin/sberdisk-auth", "auth", "remote-watch"])
        for pair in (
            ("--ca", "%d/agent-ca.pem"),
            ("--cert", "%d/client.pem"),
            ("--key", "%d/client-key.pem"),
            ("--token-file", TOKEN),
        ):
            index = command.index(pair[0])
            self.assertEqual(command[index + 1], pair[1])
        self.assertEqual(one(unit, "Service", "RuntimeDirectory"), "sberdav-credentials")
        self.assertEqual(one(unit, "Service", "RuntimeDirectoryMode"), "0700")
        self.assertEqual(one(unit, "Service", "UMask"), "0077")
        for key, expected in (
            ("NoNewPrivileges", "yes"),
            ("PrivateTmp", "yes"),
            ("PrivateDevices", "yes"),
            ("ProtectHome", "yes"),
            ("ProtectSystem", "strict"),
            ("ProtectKernelTunables", "yes"),
            ("ProtectKernelModules", "yes"),
            ("ProtectControlGroups", "yes"),
            ("RestrictSUIDSGID", "yes"),
            ("LockPersonality", "yes"),
            ("RestrictRealtime", "yes"),
            ("CapabilityBoundingSet", ""),
            ("AmbientCapabilities", ""),
            ("RestrictAddressFamilies", "AF_UNIX AF_INET AF_INET6"),
            ("Restart", "on-failure"),
        ):
            self.assertEqual(one(unit, "Service", key), expected)

    def test_mount_is_gated_by_the_watched_credential_path(self):
        path_unit = read_unit("sberdav-mount.path")
        mount_unit = read_unit("sberdav-mount.service")
        self.assertEqual(one(path_unit, "Path", "PathChanged"), TOKEN)
        self.assertEqual(one(mount_unit, "Unit", "ConditionPathExists"), TOKEN)
        self.assertEqual(one(mount_unit, "Service", "User"), "sberdav")
        self.assertEqual(one(mount_unit, "Service", "Group"), "sberdav")
        self.assertEqual(one(mount_unit, "Service", "ExecStartPre"), f"/usr/bin/test -r {TOKEN}")


if __name__ == "__main__":
    unittest.main()
