# v117 — real headless SSO renewal and bounded auth recovery

Date: 2026-11-16. Headless renewal worked with the existing dedicated
Windows Chrome SSO profile. This is a controlled live-session case, not
proof of first bootstrap, perpetual unattended login or real NAT acceptance.

## AuthManager corrections

The previous automatic 401 path bypassed renewal failure cooldown. An
offline reproducer caused **32 renewal attempts for 32 concurrent failed
refreshes**; a missing store caused 10 attempts, and mixed preemptive/401
calls caused six. These tests now require one attempt per failed credential
generation during the configured cooldown (five minutes by default).

Preemptive refresh, missing/corrupt store recovery and the 401 hook now
share failure throttling under the manager lock. Only a SHA-256 generation
fingerprint is retained for this purpose, never an extra raw JWT or a log
value. A different externally replaced credential can recover immediately;
old-generation failure status is discarded. Partially decoded invalid JSON
uses the missing-store generation instead of bypassing the cooldown.

An unchanged JWT returned by a renewal source is now `action_required`,
not successful renewal: the original file is preserved and attempts are
throttled. Explicit operator `ForceRefresh` can override automatic cooldown.
Successful rotation clears failure state, and late 401s for the old token
do not trigger another refresh. This is a **per-manager-process** guard,
not a distributed login lock. Manager `ready` status describes local
credential/renewal state, not server validation of a JWT.

## Actual Windows SSO observations

Chrome **157.0.8103.78**, Go cross-build from the pinned 1.26.10 toolchain.
Only the existing `dedicated-chrome-profile` was used; the ordinary browser
profile was untouched. No bank SSO cookie value/profile, phone, password,
OTP, OIDC state or signed URL was printed or copied to Linux.

1. The versioned Windows CLI ran `browser-renew --force` headlessly with
   a separate candidate token path in the existing protected private store.
   Normal website login produced a JWT and verified it using real
   `GET /profile` with TLS validation. A hash comparison established that
   the working token file remained unchanged.
2. Private in-process comparisons showed the candidate differed from the
   working JWT; creation/expiry hints advanced. Those hints are unverified
   scheduling metadata, not authentication evidence. An independent new CLI
   process returned **HTTP 200 (authorized)** with the candidate.
3. A second forced headless renewal on the same profile changed that
   candidate again and passed the provider's authorization check. An old
   cookie/token was not counted as renewal success.
4. The updated standard `browser-auth-windows.ps1 -Renew -Force` invoked
   the current helper and renewed the **working** protected token file.
   A separate `doctor` process returned HTTP 200 afterwards.

The browser followed the normal SberDisk/Sber ID flow. No TLS or Chromium
sandbox bypass was enabled. This live session returned tokens without an
automated account-confirmation click; a real changed confirmation layout,
expired SSO, MFA challenge or fresh-profile bootstrap is not accepted here.

The confirmation selector was hardened to refuse visible phone/OTP/password
or other text-entry fields and QR/CAPTCHA prompts even when a known-account
heading appears. An opt-in test used a **fresh empty Chrome profile** and
`about:blank` DOM fixtures, without contacting Sber ID. Nine actual browser
cases covered a known account, phone, OTP, password, QR text, ambiguous
buttons, generic consent, hidden fields and a foreign host. They passed on
native Windows alongside the AuthManager cooldown/store tests.

## Actual 401 → mTLS → real-file Range

The separately gated Linux live test constructs a deliberately invalid
local credential and first establishes that the **real provider returns
401**. The same production SDK with AuthManager then receives another
actual 401, performs exactly one credential pull from the production
`NewAgentServer`/`RemoteSource` pair over **loopback mTLS**, atomically saves
the service JWT in the consumer's private tmpfs store and succeeds on the
authorized retry. Both server and client certificate chains/names are
verified using an ephemeral test CA; no system trust store is modified.

The agent serves the newly renewed real JWT. Only that service JWT entered
Linux via stdin; SSO/browser state remained on the trusted Windows PC.
Using the **same SDK instance**, the test found the retained v116 ordinary
final and read its last 99 bytes with HTTP 206. Those bytes matched the
independent original on the v116 volume, mounted read-only. Sixteen late
old-token refresh notifications did not cause another agent pull.

```text
V117_REAL_PROVIDER_401_MTLS_SINGLE_REFRESH_206_RANGE_PASS bytes=99 refreshes=1 agent_fetches=1 provider_writes=0
--- PASS: TestV117RealProvider401MTLSHandoffAndRange (19.19s)
PASS
```

The provider calls in this separate test use SDK GET methods only; no
sandbox writer or file mutation is constructed. The browser's normal auth
session creation is separate from that read-only data-path test. mTLS ran
inside one Linux runtime, so this does not prove a PC/VPS overlay or NAT
topology, or token rotation while a FUSE mount stays attached.

## Verification and retained state

- Full offline root `go test -race` / `go vet` passed; focused auth race/vet
  passed after the final generation-status and malformed-store corrections.
- Native Windows Chrome DOM and AuthManager tests passed. Current Windows
  helper/test binaries built; rclone backend race/vet compatibility passed.
- The live auth runtime used 2 CPU/2 GiB/zero additional swap and a read-only
  root. Measured cgroup peak: **17,707,008 bytes** for this small case.
- Its test writer/agent had terminated before stopping the dedicated
  runtime. Service/consumer JWTs and ephemeral mTLS keys were in tmpfs;
  the named result volume contains only non-secret boolean/counter evidence.
- Available quota before/after: **1,087,129,633,929 bytes**; Trash before/after:
  **115,956,433 bytes**. No cloud file upload, deletion, source pruning or
  earlier uncertain-state reset was performed.

The current Windows helper filename is
`dist/sberdisk-auth-v117-windows-amd64.exe`. The standard wrapper now uses
it; default documented commands retain TLS validation. The dedicated profile
and protected working/candidate token files remain outside the repository.
Neither credentials nor profile/result-run metadata belong in a release ZIP.

## Still open

First attended bootstrap in a fresh profile; real account-confirmation/MFA
fallback; expiry/revocation cycles; non-Windows browser acceptance; unattended
agent scheduling and actual outbound-only overlay/NAT tests remain open.
No Windows scheduled task or persistent agent was installed. Ordinary rclone
RW, multi-GB/concurrent data traffic and the remaining full v1 requirements
also remain open. Do not infer guaranteed renewal from one live SSO profile.
