#!/bin/sh
# Offline kernel acceptance for a disposable Docker container or a
# transient VPS service. Both modes require loopback only and /dev/fuse.
set -eu
cpus=2
artifacts=/artifacts
cgroup=/sys/fs/cgroup
native=false
profile=kernel-preflight
timeout=25m
case "$#" in
    0) test -e /.dockerenv ;;
    3)
        case "$1" in
            --native) ;;
            --native-endurance) profile=shared-staging-endurance; timeout=80m ;;
            *) exit 2 ;;
        esac
        case "$2" in /*) artifacts="$2" ;; *) exit 2 ;; esac
        case "$3" in 1|2) cpus="$3" ;; *) exit 2 ;; esac
        native=true
        group=$(sed -n 's/^0:://p' /proc/self/cgroup)
        case "$group" in /?*) cgroup="$cgroup$group" ;; *) exit 2 ;; esac
        ;;
    *)
        echo 'Usage: vps_kernel_preflight.sh [--native|--native-endurance ABSOLUTE_BUNDLE_DIRECTORY 1|2]' >&2
        exit 2
        ;;
esac
test -c /dev/fuse
test "$(uname -s)" = Linux
test "$(cat "$cgroup/memory.max")" = 2147483648
read -r quota period < "$cgroup/cpu.max"
test "$quota" = "$((cpus * period))"
test "$(awk -F: 'NR > 2 { gsub(/ /, "", $1); print $1 }' /proc/net/dev)" = lo
# Refuse all caller-provided SberDisk knobs, including live approvals.
# Print no values or environment content.
if env | cut -d= -f1 | grep -q '^SBERDISK_'; then
    echo 'Unexpected SBERDISK environment configuration' >&2
    exit 2
fi
for tool in transmission-cli transmission-create fusermount3 mountpoint sha256sum; do
    command -v "$tool" >/dev/null
done
test -d "$artifacts"
out="$artifacts/$profile"
# Never overwrite or combine observations from distinct runs.
mkdir "$out"
cat "$cgroup/memory.events" > "$out/memory-before.txt"
cat "$cgroup/cpu.max" > "$out/cpu-max.txt"
cat "$cgroup/memory.max" > "$out/memory-max.txt"
if "$native"; then
    cd "$artifacts"
    sha256sum -c SHA256SUMS > "$out/bundle-check.txt"
    test -x ./owner
    test -x ./chunkfuse.test
    mkdir "$out/tmp"
    export TMPDIR="$out/tmp"
    export SBERDISK_COMPLETION_CLI="$artifacts/owner"
else
    command -v go >/dev/null
    test -f go.mod
    export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local CGO_ENABLED=1
    go version > "$out/go-version.txt"
    go vet . > "$out/vet.log" 2>&1
    go build -trimpath -o "$out/owner" .
    sha256sum "$out/owner" > "$out/owner.sha256"
    go version -m "$out/owner" > "$out/owner-build-info.txt"
    export SBERDISK_COMPLETION_CLI="$out/owner"
fi
export SBERDISK_V116_OFFLINE_CRASH_TEST=1
run_test() {
    if "$native"; then
        ./chunkfuse.test -test.count=1 -test.v -test.timeout="$timeout" -test.run "$1"
    else
        go test -race -count=1 -v -timeout=25m -run "$1" .
    fi
}
run_required() {
    name="$1"
    log="$out/$name.log"
    if ! run_test "^$name\$" > "$log" 2>&1; then
        tail -n 40 "$log" >&2
        exit 1
    fi
    if ! grep -F -- "--- PASS: $name (" "$log" >/dev/null ||
        grep -q '^[[:space:]]*--- SKIP:' "$log"; then
        echo "Required test not explicitly passed: $name" >&2
        exit 1
    fi
    printf '%s\tPASS\n' "$name" >> "$out/required.tsv"
    printf 'KERNEL_PREFLIGHT_PASS %s\n' "$name"
}
if [ "$profile" = shared-staging-endurance ]; then
    test "$(findmnt -n -o FSTYPE -T "$out")" = ext4
    test "$(cat "$cgroup/memory.swap.max")" = 0
    export SBERDISK_NATIVE_STAGING_ENDURANCE=1
    export SBERDISK_LARGE_STOCK_ARTIFACT_PARENT="$out"
    run_required TestOrdinaryStockEnduranceSharedStagingOnNativeExt4
    expected_passes=1
    success=OFFLINE_VPS_SHARED_STAGING_ENDURANCE_PASS
else
    run_required TestV116StockTransmissionCrashResumeKernelFUSEOffline
    run_required TestGCExecutionPendingFenceAllowsOnlyROKernelMount
    run_required TestCompletionPurgePendingFenceAllowsOnlyROKernelMount
    run_required TestCompletionBindingKernelReadOnlyRestoresWithoutWorker
    run_required TestCompletionStockTransmissionSDKKernelFUSE
    run_required TestOwnerPurgeKernelMountAndColdFinals
    expected_passes=6
    success=OFFLINE_VPS_KERNEL_PREFLIGHT_PASS
fi
cat "$cgroup/memory.peak" > "$out/memory-peak.txt"
cat "$cgroup/memory.events" > "$out/memory-after.txt"
# Require cumulative counters zero, not merely no Docker OOM kill.
awk '$1 == "oom" || $1 == "oom_kill" || $1 == "oom_group_kill" { if ($2 != 0) exit 1; n++ } END { if (n != 3) exit 1 }' "$out/memory-after.txt"
test "$(wc -l < "$out/required.tsv")" -eq "$expected_passes"
echo "$success" | tee "$out/status.txt"
