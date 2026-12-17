#!/bin/sh
# Internal offline release candidate build, not a production deployment.
# Run from a reviewed immutable source tree in a disposable Linux container.
set -eu
umask 077
test "$(uname -s)" = Linux
test "$(uname -m)" = x86_64
test -e /.dockerenv
test "$(ls /sys/class/net)" = lo
if env | cut -d= -f1 | grep -q '^SBERDISK_'; then
    echo 'Unexpected SBERDISK environment configuration' >&2
    exit 2
fi
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=1
export GOMAXPROCS=2
unset GOFLAGS GOEXPERIMENT GOOS GOARCH GOAMD64 CGO_CFLAGS CGO_CPPFLAGS CGO_CXXFLAGS CGO_LDFLAGS
export GOOS=linux GOARCH=amd64 GOAMD64=v1
test "$(go version)" = 'go version go1.26.11 linux/amd64'
test -f go.mod
test -d integrations/rclone
test -d /artifacts
out=/artifacts/rc-build
mkdir "$out"
mkdir "$out/bin" "$out/plugins-ro" "$out/plugins-rw-test" "$out/plugins-rw-account" "$out/evidence"
# Private, empty HOME; no implicit config or plugin path.
mkdir "$out/home"
export HOME="$out/home"
export XDG_CONFIG_HOME="$HOME/config" XDG_CACHE_HOME="$HOME/cache"
export RCLONE_CONFIG=/dev/null
unset RCLONE_PLUGIN_PATH
# Keep Go build cache explicitly bound by the caller before overriding HOME.
test -n "${GOCACHE:-}"
test -d "$GOCACHE"
go version > "$out/evidence/go-version.txt"
cc --version > "$out/evidence/cc-version.txt"
ldd --version > "$out/evidence/libc-version.txt"
build() {
    go build -p 2 -mod=readonly -trimpath "$@"
}
build -o "$out/bin/sberdisk-auth" ./cmd/sberdisk
build -o "$out/bin/sberdisk-chunkmerge" ./cmd/sberdisk-chunkmerge
(
    cd integrations/chunkfuse
    build -o "$out/bin/sberdisk-chunkfuse" .
)
(
    cd integrations/rclone
    build -o "$out/bin/rclone" ./cmd/rclone-host
    build -buildmode=plugin -o "$out/plugins-ro/librcloneplugin_backend_sberdisk.so" ./plugin
    build -buildmode=plugin -o "$out/plugins-rw-test/librcloneplugin_backend_sberdisk_rw_test.so" ./plugin-rwtest
    build -buildmode=plugin -o "$out/plugins-rw-account/librcloneplugin_backend_sberdisk_rw.so" ./plugin-rwaccount
    build -o "$out/bin/sberdisk-rwinspect" ./cmd/sberdisk-rwinspect
)
# Verify actual dynamic loading; the production RO host and experimental
# RW plugin are kept in separate directories to prevent accidental mixing.
mkdir "$out/empty-plugin-dir"
RCLONE_PLUGIN_PATH="$out/empty-plugin-dir" "$out/bin/rclone" config providers > "$out/evidence/providers-empty.json"
RCLONE_PLUGIN_PATH="$out/plugins-ro" "$out/bin/rclone" config providers > "$out/evidence/providers-ro.json"
RCLONE_PLUGIN_PATH="$out/plugins-rw-test" "$out/bin/rclone" config providers > "$out/evidence/providers-rw-test.json"
RCLONE_PLUGIN_PATH="$out/plugins-rw-account" "$out/bin/rclone" config providers > "$out/evidence/providers-rw-account.json"
for forbidden in sberdisk sberdisk_rw_test sberdisk_rw; do
    if grep -q '"Name": "'"$forbidden"'"' "$out/evidence/providers-empty.json"; then
        echo "Unexpected embedded backend: $forbidden" >&2
        exit 1
    fi
done
grep -q '"Name": "sberdisk"' "$out/evidence/providers-ro.json"
grep -q '"Name": "sberdisk_rw_test"' "$out/evidence/providers-rw-test.json"
# backendrw delegates reads to backend; its import registers RO too.
# The asymmetric safety contract is that the RO-only plugin NEVER
# registers RW. The separate experimental plugin registers both.
grep -q '"Name": "sberdisk"' "$out/evidence/providers-rw-test.json"
if grep -q '"Name": "sberdisk_rw_test"' "$out/evidence/providers-ro.json"; then
    echo 'Unexpected RW registration in RO-only plugin' >&2
    exit 1
fi
grep -q '"Name": "sberdisk_rw"' "$out/evidence/providers-rw-account.json"
for group in empty ro rw-test; do
    if grep -q '"Name": "sberdisk_rw"' "$out/evidence/providers-$group.json"; then
        echo "Unexpected account RW registration in $group" >&2
        exit 1
    fi
done
for group in empty ro rw-test rw-account; do
    if grep -q '"Name": "sberdisk_mockrw"' "$out/evidence/providers-$group.json"; then
        echo 'Unexpected mock backend registration' >&2
        exit 1
    fi
done
"$out/bin/rclone" version > "$out/evidence/rclone-version.txt"
grep -q '^rclone v1.75.2' "$out/evidence/rclone-version.txt"
(
    cd "$out"
    for file in bin/* plugins-ro/* plugins-rw-test/* plugins-rw-account/*; do
        go version -m "$file" > "evidence/$(basename "$file").buildinfo.txt"
        ldd "$file" > "evidence/$(basename "$file").ldd.txt"
        if grep -q 'not found' "evidence/$(basename "$file").ldd.txt"; then
            echo "Missing dynamic dependency: $file" >&2
            exit 1
        fi
    done
    sha256sum bin/* plugins-ro/* plugins-rw-test/* plugins-rw-account/* > SHA256SUMS
    sha256sum -c SHA256SUMS
)
cat /sys/fs/cgroup/memory.peak > "$out/evidence/memory-peak.txt"
cat /sys/fs/cgroup/memory.events > "$out/evidence/memory-events.txt"
awk '$1 == "oom" || $1 == "oom_kill" || $1 == "oom_group_kill" { if ($2 != 0) exit 1; n++ } END { if (n != 3) exit 1 }' "$out/evidence/memory-events.txt"
echo OFFLINE_RC_BUILD_PASS | tee "$out/evidence/status.txt"
