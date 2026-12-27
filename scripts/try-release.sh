#!/usr/bin/env bash
# Unpacks an archive of package-release.sh and tries the program in it on a sample heap dump.
# Usage: try-release.sh ARCHIVE [TAG], where a TAG has to match the version of the program.
set -euo pipefail

archive="${1:?usage: try-release.sh ARCHIVE [TAG]}"
tag="${2:-}"
sums="$(cd "$(dirname "$0")/../compare" && pwd)/SHA256SUMS"
dump=leak_asynctask_o.hprof

tar -xzf "${archive}"
hematoma="./$(basename "${archive}" .tar.gz)/hematoma"
curl -fsSL --retry 5 --retry-delay 10 -o "${dump}" \
  "https://raw.githubusercontent.com/square/leakcanary/v3.0-alpha-9/shark/shark-android/src/test/resources/${dump}"
grep -F "  ${dump}" "${sums}" | shasum -a 256 -c -

"${hematoma}" --version | grep -F "${tag#v}"
"${hematoma}" summary "${dump}"
"${hematoma}" analyze "${dump}" | tee report.txt
grep -F '1 APPLICATION LEAKS' report.txt
