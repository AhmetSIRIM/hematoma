#!/bin/bash
#
# Runs hematoma and Shark on the same heap dumps and compares what they print.
#
# Usage: compare/run.sh [MODE [FILE...]]
# Without MODE, every mode in the list below runs. FILEs are compared in
# addition to the downloaded sample dumps. Run compare/fetch.sh first.

set -euo pipefail

readonly all_modes=(summary leaking)

files=()
modes=("${all_modes[@]}")
if (($# > 0)); then
  modes=("$1")
  shift
fi
for file in "$@"; do
  files+=("$(cd "$(dirname "${file}")" && pwd)/$(basename "${file}")")
done

cd "$(dirname "$0")/.."
readonly cache="${HEMATOMA_CACHE:-${HOME}/.cache/hematoma}"
readonly classpath="${cache}/shark-cli-3.0-alpha-9/lib/*"

samples=()
while read -r _ name || [[ -n "${name}" ]]; do
  if [[ "${name}" == *.hprof ]]; then
    samples+=("${cache}/dumps/${name}")
  fi
done <compare/SHA256SUMS
if ((${#samples[@]} == 0)); then
  echo "compare/SHA256SUMS lists no heap dump" >&2
  exit 1
fi

blood build -o hematoma

out="$(mktemp -d)"
trap 'rm -rf "${out}"' EXIT

total=0
same=0
# ${files[@]+...} keeps an empty array from failing under set -u on old Bash.
for mode in "${modes[@]}"; do
  for file in "${samples[@]}" ${files[@]+"${files[@]}"}; do
    total=$((total + 1))
    label="${mode} $(basename "${file}")"
    if ! java -cp "${classpath}" compare/Oracle.java "${mode}" "${file}" \
      >"${out}/shark" 2>"${out}/error"; then
      echo "FAILED     ${label}: the oracle failed"
      head -n 5 "${out}/error"
    elif ! ./hematoma "${mode}" "${file}" >"${out}/hematoma" 2>"${out}/error"; then
      echo "FAILED     ${label}: hematoma failed"
      head -n 5 "${out}/error"
    elif [[ ! -s "${out}/shark" || ! -s "${out}/hematoma" ]]; then
      echo "DIFFERENT  ${label}: empty output"
    elif cmp -s "${out}/shark" "${out}/hematoma"; then
      echo "same       ${label}"
      same=$((same + 1))
    else
      echo "DIFFERENT  ${label} (< Shark, > hematoma)"
      # diff exits 1 when the files differ, which is expected here.
      { diff "${out}/shark" "${out}/hematoma" || true; } | head -n 6
    fi
  done
done

echo "${same} of ${total} the same"
((total > 0 && same == total))
