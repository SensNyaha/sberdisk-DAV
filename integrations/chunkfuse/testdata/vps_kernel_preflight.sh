#!/bin/sh
# Offline pre-VPS acceptance only. Run from the chunkfuse module inside
# a disposable Docker container with --network none --cpus 2 --memory 2g,
# CAP_SYS_ADMIN and /dev/fuse. No account credentials or live provider.
set -eu
test -e /.dockerenv
test -c /dev/fuse
test "$(uname -s)" = Linux
test "$(cat /sys/fs/cgroup/memory.max)" = 2147483648
read -r quota period < /sys/fs/cgroup/cpu.max
test "$quota" -eq "$((2 * period))"
test "$(ls /sys/class/net)" = lo
# Refuse all caller-provided SberDisk knobs, including live approvals.
# Print no values or environment content.
if env | cut -d= -f1 | grep -q '^SBERDISK_'; then
    echo 'Unexpected SBERDISK environment configuration' >&2
    exit 2
fi
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local CGO_ENABLED=1
for tool in go transmission-cli transmission-create fusermount3 mountpoint sha256sum; do
    command -v "$tool" >/dev/null
done
test -f go.mod
test -d /artifacts
out=/artifacts/kernel-preflight
# Never overwrite or combine observations from distinct runs.
mkdir "$out"
cat /sys/fs/cgroup/memory.events > "$out/memory-before.txt"
go version > "$out/go-version.txt"
go vet . > "$out/vet.log" 2>&1
go build -trimpath -o "$out/owner" .
sha256sum "$out/owner" > "$out/owner.sha256"
go version -m "$out/owner" > "$out/owner-build-info.txt"
export SBERDISK_COMPLETION_CLI="$out/owner"
export SBERDISK_V116_OFFLINE_CRASH_TEST=1
run_required() {
    name="$1"
    log="$out/$name.log"
    if ! go test -race -count=1 -v -timeout=25m -run "^$name\$" . > "$log" 2>&1; then
        tail -n 40 "$log" >&2
        exit 1
    fi
    if ! grep -F -- "--- PASS: $name (" "$log" >/dev/null ||
        grep -q '^--- SKIP:' "$log"; then
        echo "Required test not explicitly passed: $name" >&2
        exit 1
    fi
    printf '%s\tPASS\n' "$name" >> "$out/required.tsv"
    printf 'KERNEL_PREFLIGHT_PASS %s\n' "$name"
}
run_required TestV116StockTransmissionCrashResumeKernelFUSEOffline
run_required TestGCExecutionPendingFenceAllowsOnlyROKernelMount
run_required TestCompletionPurgePendingFenceAllowsOnlyROKernelMount
run_required TestCompletionBindingKernelReadOnlyRestoresWithoutWorker
run_required TestCompletionStockTransmissionSDKKernelFUSE
run_required TestOwnerPurgeKernelMountAndColdFinals
cat /sys/fs/cgroup/memory.peak > "$out/memory-peak.txt"
cat /sys/fs/cgroup/memory.events > "$out/memory-after.txt"
# Require cumulative counters zero, not merely no Docker OOM kill.
awk '$1 == "oom" || $1 == "oom_kill" || $1 == "oom_group_kill" { if ($2 != 0) exit 1; n++ } END { if (n != 3) exit 1 }' "$out/memory-after.txt"
test "$(wc -l < "$out/required.tsv")" -eq 6
echo OFFLINE_VPS_KERNEL_PREFLIGHT_PASS | tee "$out/status.txt"
