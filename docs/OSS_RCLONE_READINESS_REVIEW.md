# Open-source and rclone community readiness review (2026-11-01)

## Relevant upstream documentation

- https://github.com/rclone/rclone/blob/master/CONTRIBUTING.md
- https://github.com/rclone/rclone_out_of_tree_example
- https://github.com/rclone/rclone/blob/master/fs/types.go

These are readiness observations, NOT an upstream review,
approval, or guarantee of acceptance.

## What already aligns

- MIT license and public CI workflow exist.
- There is a native out-of-tree rclone `fs.Fs` adapter with
  `List`, `NewObject`, HTTP range `Open`, `Mkdir`,
  experimental create-only `Put`, `Remove`; deliberate
  read-only production adapter refuses writes.
- Offline mock tests, race tests, FUSE failure injection,
  rootless WebDAV gateway and release integrity gates exist.
- Writes fail closed on uncertain session outcomes and persist
  quarantine records; credentials and real HAR are not committed.
- Go plugin and custom compiled rclone-host paths both exist.

## Hard blockers to an upstream rclone backend PR

1. Upstream explicitly requests `go build`, `make quicktest`,
   a **clean real backend integration suite** through
   `go run ./fstest/test_all -backends sberdisk` and a
   dedicated account for continuous maintainer testing.
   None is demonstrated for the official rclone tree.
2. The mutable backend is intentionally sandbox-only, refuses
   overwrite `Object.Update` and lacks verified user-facing
   server-side `Copy`, `Move`, `DirMove`, robust
   SetModTime and indeterminate-size streaming. This is not
   a general-purpose feature-complete RW remote.
3. The API is unofficial and authenticated by a manually
   obtained browser Sber ID cookie/JWT. Safe, documented
   long-running refresh, provider change-handling, and
   legal/ToS review are still pending.
4. Current module paths use `example.com/go-sberdisk`
   placeholders, and the project has multiple experimental
   labs, private deployment modes and historical diagnostics.
   An upstream contribution should be a small backend
   with regular rclone module/layout/docs conventions.
5. rclone suggests `fs/fshttp` transport or `lib/rest`
   so user-agent, retries, timeouts, debug and rate limits
   work consistently; the current Go SDK uses custom
   `net/http` clients. Reconcile behavior before merge.
6. rclone expects reproducible docs, filename encoding
   validation via `rclone test info`, representative
   real-cloud semantics tests, and documented limits.

## Distribution prospects

As a third-party project, a **custom rclone binary** bundling
the backend is feasible and works on more platforms.
Out-of-tree `.so` plugin mode requires an identical
host rclone/Go build and is limited to platforms supported by
Go plugins. Distribute both with explicit version compatibility.

## Honest readiness label

Current status: useful **experimental independent backend +
read-only WebDAV gateway**, not upstream-ready nor production
general-purpose RW. No basis for declaring compliance with
all rclone backend tests until they run on a real remote.
Keep the chunk compactor optional to the standard filesystem
interface, not a substitute for native files.

Priorities: create real integration test account, ensure
exact source/version reproducibility and transport flags,
finish session/overwrite semantics, exercise rclone
`fstests` against provider, improve token lifecycle,
document error/feature matrix and upstream-compatible
configuration and security boundaries.
