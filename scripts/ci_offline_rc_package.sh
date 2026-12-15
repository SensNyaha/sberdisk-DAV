#!/usr/bin/env bash
set -euo pipefail

repo="$(git rev-parse --show-toplevel)"
cd "$repo"
work="$(mktemp -d "${RUNNER_TEMP:?}/offline-rc.XXXXXX")"
mkdir -p "$work/context" "$work/build-1" "$work/build-2" "$work/gocache/go-build"

commit="$(git rev-parse HEAD)"
# Ignore host-wide core.autocrlf: Windows Git otherwise exports CRLF for files
# without an explicit eol attribute, changing the sealed source archive.
git -c core.autocrlf=false archive --format=tar --output "$work/source.tar" "$commit"
tar -xf "$work/source.tar" -C "$work/context"
python3 - "$work/source.tar" <<'PY'
import sys
from pathlib import Path

sys.path.insert(0, "scripts")
from package_offline_rc import inspect_source

with Path(sys.argv[1]).open("rb") as source:
    commit, files = inspect_source(source)
print(f"sealed source audit passed: commit={commit} files={files}")
PY

image="sberdisk-offline-rc-builder:$commit"
docker build --pull \
  --file "$work/context/deploy/docker/offline-rc/Dockerfile" \
  --tag "$image" "$work/context"

run_build() {
  docker run --rm --network none --cpus=2 --memory=2g --memory-swap=2g \
    --pids-limit=256 --user "$(id -u):$(id -g)" \
    --cap-drop=ALL --security-opt=no-new-privileges --read-only \
    --tmpfs /tmp:rw,noexec,nosuid,size=1g \
    --mount "type=bind,source=$1,target=/artifacts" \
    --mount "type=bind,source=$work/gocache,target=/cache" \
    --env GOCACHE=/cache/go-build "$image"
}

run_build "$work/build-1"
run_build "$work/build-2"
python3 scripts/audit_offline_rc_build.py "$work/build-1/rc-build"
python3 scripts/audit_offline_rc_build.py "$work/build-2/rc-build"
cmp "$work/build-1/rc-build/SHA256SUMS" "$work/build-2/rc-build/SHA256SUMS"

source_sha="$(sha256sum "$work/source.tar" | cut -d' ' -f1)"
builder="$work/context/scripts/build_offline_rc.sh"
builder_sha="$(sha256sum "$builder" | cut -d' ' -f1)"
for n in 1 2; do
  python3 scripts/package_offline_rc.py build \
    --root "$work/build-$n/rc-build" --source "$work/source.tar" \
    --source-sha256 "$source_sha" --builder "$builder" \
    --builder-sha256 "$builder_sha" --commit "$commit" \
    --output "$work/candidate-$n.zip" > "$work/package-$n.json"
  python3 scripts/package_offline_rc.py verify "$work/candidate-$n.zip"
done
cmp "$work/candidate-1.zip" "$work/candidate-2.zip"
sha256sum "$work/candidate-1.zip"
printf 'OFFLINE_RC_PACKAGE_REPRODUCIBLE_PASS commit=%s\n' "$commit"

artifact_dir="${GITHUB_WORKSPACE:?}/dist/ci-offline-rc"
if [[ -e "$artifact_dir" ]]; then
  printf 'OFFLINE_RC_ARTIFACT_DESTINATION_EXISTS\n' >&2
  exit 1
fi
mkdir -p "$artifact_dir"
cp "$work/candidate-1.zip" "$artifact_dir/go-sberdisk-internal-rc-linux-amd64.zip"
cp "$work/package-1.json" "$artifact_dir/package-report.json"
(
  cd "$artifact_dir"
  sha256sum go-sberdisk-internal-rc-linux-amd64.zip package-report.json > SHA256SUMS
)
printf 'OFFLINE_RC_ARTIFACT_READY path=dist/ci-offline-rc\n'
