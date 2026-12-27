#!/bin/bash
#
# Downloads the sample heap dumps and shark-cli, and checks them against
# SHA256SUMS. A file that is already there and correct is not downloaded again.
# The download folder is $HEMATOMA_CACHE, or ~/.cache/hematoma.
#
# Usage: compare/fetch.sh [2.14]
# With 2.14, that version of shark-cli is downloaded too, for cmd/measure.

set -euo pipefail

if (($# > 1)) || [[ $# == 1 && "$1" != 2.14 ]]; then
  echo "usage: compare/fetch.sh [2.14]" >&2
  exit 2
fi

here="$(cd "$(dirname "$0")" && pwd)"
readonly sums="${here}/SHA256SUMS"
readonly cache="${HEMATOMA_CACHE:-${HOME}/.cache/hematoma}"
readonly repo='https://raw.githubusercontent.com/square/leakcanary/v3.0-alpha-9'
readonly releases='https://github.com/square/leakcanary/releases/download'
readonly android='shark/shark-android/src/test/resources'
readonly common='shark/shark/src/test/resources'
readonly dumps=(
  "${android}/compose_leak.hprof"
  "${android}/gc_root_in_non_primary_heap.hprof"
  "${android}/gcroot_unknown_object.hprof"
  "${android}/leak_asynctask_m.hprof"
  "${android}/leak_asynctask_o.hprof"
  "${android}/leak_asynctask_pre_m.hprof"
  "${android}/unloaded_classes-stripped.hprof"
  "${common}/hashmap_api_25.hprof"
  "${common}/safe_iterable_map.hprof"
  'leakcanary/leakcanary-android-instrumentation/src/androidTest/assets/large-dump.hprof'
)

# Succeeds if the file at $1 has the checksum listed for its name.
checksum_ok() {
  local line
  line="$(grep "  $(basename "$1")\$" "${sums}")"
  (cd "$(dirname "$1")" && shasum -a 256 --check --status <<<"${line}")
}

# Downloads URL $1 to path $2 and keeps it only if its checksum matches.
fetch() {
  if [[ -f "$2" ]] && checksum_ok "$2"; then
    return
  fi
  local part
  part="$(mktemp -d "${cache}/download.XXXXXX")"
  echo "downloading $(basename "$2")"
  curl --fail --silent --show-error --location --retry 3 \
    --output "${part}/$(basename "$2")" "$1"
  if ! checksum_ok "${part}/$(basename "$2")"; then
    echo "wrong checksum: $1" >&2
    exit 1
  fi
  mv "${part}/$(basename "$2")" "$2"
  rmdir "${part}"
}

# Downloads shark-cli of version $1 and unpacks it.
fetch_shark() {
  local shark="shark-cli-$1" unpack
  fetch "${releases}/v$1/${shark}.zip" "${cache}/${shark}.zip"
  if [[ ! -d "${cache}/${shark}" ]]; then
    unpack="$(mktemp -d "${cache}/unpack.XXXXXX")"
    unzip -q "${cache}/${shark}.zip" -d "${unpack}"
    mv "${unpack}/${shark}" "${cache}/${shark}"
    rmdir "${unpack}"
  fi
}

mkdir -p "${cache}/dumps"
for path in "${dumps[@]}"; do
  fetch "${repo}/${path}" "${cache}/dumps/$(basename "${path}")"
done

fetch_shark 3.0-alpha-9
if (($# == 1)); then
  fetch_shark "$1"
fi
