"""Static guard for the native mTLS credential watcher and mount units."""
from pathlib import Path
import os
import re
import subprocess
import tempfile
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
    def test_ssh_token_push_is_a_fixed_verified_import(self):
        helper = (ROOT / "deploy" / "ssh" / "sberdav-token-push.sh").read_text(encoding="utf-8")
        self.assertIn('[ "$#" -ne 0 ]', helper)
        self.assertIn('"${SSH_ORIGINAL_COMMAND:-}"', helper)
        self.assertIn("/usr/local/libexec/sberdav-auth-token-owner " + TOKEN, helper)
        self.assertLess(helper.index("sberdav-auth-token-owner"), helper.index("runuser -u sberdav"))
        self.assertIn("/usr/sbin/runuser -u sberdav --", helper)
        self.assertIn("sberdisk-auth token import", helper)
        self.assertIn("--verify --file " + TOKEN, helper)
        self.assertNotIn("eval ", helper)
        self.assertNotIn("$SSH_ORIGINAL_COMMAND", helper.splitlines()[-1])

    def test_windows_renewal_delivery_is_pinned_and_stdin_only(self):
        runner = (ROOT / "deploy" / "ssh" / "renew-and-push-vps.ps1").read_text(encoding="utf-8")
        self.assertIn("'auth', 'browser-renew'", runner)
        self.assertIn("RedirectStandardOutput = $true", runner)
        self.assertIn("RedirectStandardError = $true", runner)
        self.assertIn("$renewProcess.StandardError.ReadToEndAsync()", runner)
        self.assertIn("WaitForExit(60000)", runner)
        self.assertIn("function Stop-ProcessQuietly([Diagnostics.Process]$Child)", runner)
        self.assertEqual(runner.count("Stop-ProcessQuietly $process"), 2)
        self.assertEqual(runner.count("Stop-ProcessQuietly $renewProcess"), 2)
        self.assertIn("function Get-DeliveryFailureReason([string]$Output, [int]$ExitCode)", runner)
        for reason in ("remote-policy", "ssh-auth", "host-key", "transport", "remote-import", "ssh-timeout", "token-invalid"):
            self.assertIn(reason, runner)
        self.assertIn('delivery=failed reason=$deliveryFailureReason', runner)
        self.assertNotIn('Write-AuthStatus $sshErrorOutput', runner)
        self.assertNotIn("--force", runner)
        self.assertIn("RedirectStandardInput = $true", runner)
        self.assertIn("StrictHostKeyChecking=yes", runner)
        self.assertIn("HostKeyAlias=5.183.189.127", runner)
        self.assertIn("UserKnownHostsFile=$knownHosts", runner)
        self.assertIn("-Seconds 3600", runner)
        self.assertNotIn("StandardInput = $authorization", runner)
        self.assertIn("$script:lastRenewStatus = $renewStatus", runner)
        self.assertIn("renewal=manual-login-required delivery=not-attempted", runner)
        manual_renewal_exit = runner.index("return $false", runner.index("if ($renewStatus -eq 'manual-login-required')"))
        token_read = runner.index("$credential = Get-Content -LiteralPath $tokenFile")
        self.assertLess(manual_renewal_exit, token_read)
        stop_on_manual = runner.index("if ($script:lastRenewStatus -eq 'manual-login-required')")
        stop_log = runner.index("worker=stopped reason=manual-login-required", stop_on_manual)
        stop_exit = runner.index("exit 0", stop_log)
        next_cycle = runner.index("Start-Sleep -Seconds 3600", stop_exit)
        self.assertLess(stop_exit, next_cycle)
        self.assertIn("-RestartCount 3", runner)
        self.assertIn("-RestartInterval (New-TimeSpan -Minutes 2)", runner)
        self.assertIn("$recoveryTrigger = New-ScheduledTaskTrigger -Once", runner)
        self.assertIn("-RepetitionInterval (New-TimeSpan -Hours 1)", runner)
        self.assertIn("-RepetitionDuration (New-TimeSpan -Days 3650)", runner)
        self.assertIn("-Trigger @($taskTrigger, $recoveryTrigger)", runner)
        stop_logs = [m.start() for m in re.finditer(
            "worker=stopped reason=manual-login-required", runner)]
        self.assertEqual(len(stop_logs), 2)
        for marker in stop_logs:
            self.assertLess(runner.index("exit 0", marker),
                            runner.index("exit 1", marker) if "exit 1" in runner[marker:] else len(runner))

    def test_watcher_uses_private_load_credentials_and_tmpfs_token(self):
        unit = read_unit("sberdav-auth-watch.service")
        service = unit["Service"]
        self.assertEqual(one(unit, "Service", "User"), "sberdav")
        self.assertEqual(one(unit, "Service", "Group"), "sberdav")
        self.assertEqual(one(unit, "Service", "ExecStartPre"),
                         "+/usr/local/libexec/sberdav-auth-token-owner " + TOKEN)
        self.assertEqual(one(unit, "Service", "EnvironmentFile"), "/etc/sberdav/auth-watch.env")
        self.assertNotIn("Environment", service)
        self.assertEqual(set(service["LoadCredential"]), {
            "agent-ca.pem:/etc/sberdav/pki/agent-ca.pem",
            "client.pem:/etc/sberdav/pki/client.pem",
            "client-key.pem:/etc/sberdav/pki/client-key.pem",
        })
        command = one(unit, "Service", "ExecStart").split()
        self.assertEqual(command[:3], ["/opt/sberdav/current/bin/sberdisk-auth", "auth", "remote-watch"])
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
        owner_helper = (UNITS / "sberdav-auth-token-owner.sh").read_text(encoding="utf-8")
        self.assertIn('if [ -L "$token" ]; then', owner_helper)
        self.assertIn('chown --no-dereference sberdav:sberdav -- "$token"', owner_helper)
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
        self.assertEqual(one(path_unit, "Path", "PathExists"), TOKEN)
        self.assertEqual(one(path_unit, "Path", "PathChanged"), TOKEN)
        self.assertEqual(one(path_unit, "Path", "Unit"), "sberdav-mount.service")
        self.assertFalse((UNITS / "sberdav-mount-refresh.service").exists())
        self.assertEqual(one(mount_unit, "Unit", "ConditionPathExists"), TOKEN)
        self.assertEqual(one(mount_unit, "Service", "User"), "sberdav")
        self.assertEqual(one(mount_unit, "Service", "Group"), "sberdav")
        self.assertNotIn("LoadCredential", mount_unit["Service"])
        self.assertEqual(mount_unit["Service"]["ExecStartPre"], [
            "+/usr/local/libexec/sberdav-auth-token-owner " + TOKEN,
            "/usr/bin/test -r " + TOKEN,
        ])
        self.assertNotIn("RuntimeDirectory", mount_unit["Service"])
        self.assertEqual(one(mount_unit, "Service", "SuccessExitStatus"), "143 SIGTERM")
        command = one(mount_unit, "Service", "ExecStart").split()
        self.assertEqual(command[-1], TOKEN)
        launcher = (UNITS / "sberdav-mount-ro.sh").read_text(encoding="utf-8")
        self.assertIn('if [ "$#" -ne 4 ]; then', launcher)
        self.assertIn('export RCLONE_CONFIG_SBER_TOKEN_FILE="$4"', launcher)

    def test_rollout_watchdog_is_one_shot_and_restores_exact_baseline(self):
        service = read_unit("sberdav-v1-rollback.service")
        timer = read_unit("sberdav-v1-rollback.timer")
        self.assertEqual(one(service, "Unit", "ConditionPathExists"),
                         "/run/sberdav-v1-rollout.armed")
        self.assertEqual(one(service, "Service", "ExecStart"),
                         "/usr/local/libexec/sberdav-v1-rollback")
        self.assertEqual(one(service, "Service", "TimeoutStartSec"), "150")
        self.assertEqual(one(timer, "Timer", "OnActiveSec"), "180s")
        self.assertEqual(one(timer, "Timer", "Unit"), "sberdav-v1-rollback.service")

        rollback = (UNITS / "sberdav-v1-rollback.sh").read_text(encoding="utf-8")
        for expected in (
            "unit_backup=/var/lib/sberdav-maintenance/sberdav-mount.service-pre-v1-20261216",
            "config_backup=/var/lib/sberdav-maintenance/rclone.conf-pre-v1-20261216",
            "unit_sha=92d547933ca663fdd652170f58ce2f6bc8d7bc95fc170a2a0aad6c64bf8e6197",
            "config_sha=283bcccc89d8df9f9c94a3f48a1ad675f6bc65afd52c4829b0430b026b138532",
            "[ ! -L \"$armed\" ] || fail marker-invalid",
            "[ ! -L \"$unit_target\" ] || fail unit-target-symlink",
            "systemctl disable sberdav-mount.path",
            "systemctl daemon-reload",
            "findmnt -rn -T /mnt/sberdisk",
            "timeout --signal=TERM 45s runuser -u sberdav",
            "rm -f -- \"$armed\"",
        ):
            self.assertIn(expected, rollback)
        self.assertLess(rollback.index('hash_is "$unit_backup"'),
                        rollback.index('systemctl stop sberdav-mount.service'))
        self.assertLess(rollback.index('systemctl stop sberdav-mount.service'),
                        rollback.index('install -o root -g root -m 0644'))
        self.assertLess(rollback.index('restored-api-list-failed'),
                        rollback.index('rm -f -- "$armed"'))

    @unittest.skipUnless(os.name == "posix", "the production launcher is a POSIX shell script")
    def test_mount_launcher_uses_the_loaded_credential_without_reading_or_printing_it(self):
        launcher = UNITS / "sberdav-mount-ro.sh"
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            release = root / "release"
            binary_dir = release / "bin"
            plugin_dir = release / "plugins-ro"
            binary_dir.mkdir(parents=True)
            plugin_dir.mkdir()
            fake = binary_dir / "rclone"
            capture = root / "capture.txt"
            fake.write_text(
                "#!/bin/sh\n"
                "printf 'TOKEN_FILE=%s\\n' \"$RCLONE_CONFIG_SBER_TOKEN_FILE\" > \"$CAPTURE\"\n"
                "printf 'PLUGIN_PATH=%s\\n' \"$RCLONE_PLUGIN_PATH\" >> \"$CAPTURE\"\n"
                "printf 'ARG=%s\\n' \"$@\" >> \"$CAPTURE\"\n",
                encoding="utf-8",
            )
            fake.chmod(0o755)
            plugin = plugin_dir / "librcloneplugin_backend_sberdisk.so"
            plugin.write_bytes(b"fixture plugin marker")
            config = root / "rclone.conf"
            config.write_text("[sber]\ntype = sberdisk\n", encoding="utf-8")
            mount = root / "mount"
            mount.mkdir()
            token = root / "loaded-token.json"
            token.write_text('{"Authorization":"do-not-read-or-print"}', encoding="utf-8")
            result = subprocess.run(
                ["sh", str(launcher), str(release), str(config), str(mount), str(token)],
                env={**os.environ, "CAPTURE": str(capture)},
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            recorded = capture.read_text(encoding="utf-8")
            self.assertIn(f"TOKEN_FILE={token}", recorded)
            self.assertIn(f"PLUGIN_PATH={plugin_dir}", recorded)
            self.assertIn("ARG=--read-only", recorded)
            self.assertIn("ARG=--vfs-cache-mode=off", recorded)
            self.assertNotIn("do-not-read-or-print", recorded + result.stdout + result.stderr)


if __name__ == "__main__":
    unittest.main()
