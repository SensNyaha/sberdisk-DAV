# v44 — Windows token bind mount: 0600 via container tmpfs

Date: 2026-11-02.

## Incident and root cause

The operator initiated v43 with an explicit unique sandbox and
`-ApproveCloudWrites`. The isolated Linux container rejected the
read-only Windows bind mount at the local SDK credential preflight:

```text
sandbox creation: read credentials: token permissions must be 0600
```

No cloud mutation was attempted during this run. Docker removed
the disposable test container and retained two evidence volumes.
We separately inspected those volumes by read-only containers:
both had **zero files**, and the original test container was absent.

The SDK's `0600` permission requirement is correct. Docker
Desktop's Windows bind-mount permissions cannot be fixed reliably
with `icacls` or a `chmod` applied to the read-only bind source.

## Remediation

`scripts/test_v43_live_plugin_rw_manual.ps1` now:
1. Mounts the operator-supplied Windows JSON read-only at
   `/run/sberdisk-source/token.json`.
2. Creates a **separate 1 MiB tmpfs** mounted at
   `/run/sberdisk` with mode `0700`.
3. Copies the source inside the isolated container, with
   `umask 077`, then sets and verifies file mode `0600`.
4. Starts the normal sandbox test only after permissions and
   nonempty content pass.

The secret is **not** copied to any Docker persistent volume,
host staging folder, repository, or image layer; only the
existing Windows source and ephemeral container tmpfs hold
copies of the credential. Docker removes the disposable
container on exit. The RO production mount is untouched.

## Offline reproduction and result

`scripts/test_v44_windows_bind_tmpfs_token.ps1` reproduces the
same Docker Desktop Windows-bind path using a **synthetic, fake**
JSON file and a `--network none --read-only` test container.
It checks tmpfs and the exact `0600` file permission. It
does not use real SberDisk credentials or access any provider.

Actual output:

```text
V44_WINDOWS_BIND_TO_TMPFS_0600_TOKEN_OFFLINE_PASS
```

On the next operator retry, use a **new TestId** because the
original invocation retained its two empty evidence volumes.
The previous sandbox root can be reused only because the
observed run failed before any API mutation; the SDK will
also reject an already existing sandbox root.

No real cloud rename/copy/move result should be claimed until
the corrected manual acceptance completes successfully.
