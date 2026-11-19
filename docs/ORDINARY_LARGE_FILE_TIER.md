# First ordinary large-file tier

New ordinary namespaces allow an explicit `-max-live-file-bytes` up to
134217728 bytes (128 MiB). The CLI default and legacy layout ceiling
remain 100000000 bytes. The ordinary adapter and transfer ledger validate
the same bound. A larger cap requires the ordinary adapter and the original
ownership journal. The explicit cumulative payload ceiling is 2 GB. The
default remains 500 MB and the attempt-count guard still applies. All
reservations survive restart with the same budget file and scope.

GC and purge plans accept the larger final size only with ordinary route
provenance. Review and execution still require the original final owner
receipt, object identity and SHA-256. Increasing the final limit does not
grant cleanup authority or change the required source proofs.

The first test uses one 117440549-byte file, 2 MiB immutable blocks, a
16 MiB dirty stage and a 32 MiB Transmission write cache. Stock Transmission
gets ranges from a deterministic
HTTP webseed. The test creates metainfo and the expected SHA-256 by reading
that generator in bounded buffers. It never writes a seed file. Production
CLI completion verifies the torrent pieces and publishes the ordinary final.
An unmounted GET-only plan checks the full final and every source. A separate
kernel RO mount compares three ranges, including the tail, and rejects a
write open. A one-second sample tracks allocated namespace bytes.

The fixture exercises bounded multipart prefetch and the existing ordered
parallel block reader. Live upload, finalization and readback are charged to
the same ledger, including pessimistic reservations. Only the fresh fixture
is eligible for writes. The test retains all sources and measures used quota.

The tuned kernel run passed in 195.00s against the offline backend. It
verified all 117440549 final bytes, 87 source objects and cold range reads.
Peak sampled namespace allocation was 16875520 bytes. The owner admitted
1004666918 application bytes before the separate review. This counter
includes repeated reads and intermediate generations. It led to the
explicit 2 GB ceiling for the live test. The first run used the zero-cache
stock fixture and a smaller dirty stage. It verified the final but hit the
test timeout during the follow-up read-only plan. The tuned fixture and
longer test timeout were checked in a fresh offline run.

The ChunkFS and SDK race suites passed, as did the focused kernel preparation
regression and vet. The final 2 GB build also passed the focused configuration
guards and vet. The live run uses this build.

The larger CLI cap is an experimental admission policy. It does not declare
a provider maximum. The 256/512 MiB, GiB and multi-file tiers need their own
measurements and a transfer ceiling suitable for their multiple verification
passes. This test does not exercise HTTP interruption or device reboot.
