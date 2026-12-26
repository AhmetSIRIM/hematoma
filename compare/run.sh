#!/bin/bash
#
# Runs hematoma and Shark on the same heap dumps and compares what they print.
#
# Usage: compare/run.sh [MODE [FILE...]]
# Without MODE, every mode in the list below runs. FILEs are compared in
# addition to the downloaded sample dumps. Run compare/fetch.sh first.
#
# With HEMATOMA_ANSWERS set to a folder, Shark's answers are kept there and used
# again for the same dump, mode, version of Shark and compare/Oracle.java.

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

answers="${HEMATOMA_ANSWERS:-}"
if [[ -n "${answers}" ]]; then
  answers="$(mkdir -p "${answers}" && cd "${answers}" && pwd)"
fi

cd "$(dirname "$0")/.."
readonly cache="${HEMATOMA_CACHE:-${HOME}/.cache/hematoma}"
readonly shark='shark-cli-3.0-alpha-9'
readonly classpath="${cache}/${shark}/lib/*"

checksum() {
  shasum -a 256 <"$1" | cut -d ' ' -f 1
}

# Writes Shark's answer for mode $1 and dump $2 to ${out}/shark.
ask_shark() {
  local kept=''
  note=''
  if [[ -n "${answers}" ]]; then
    kept="${answers}/$1-${shark}-$(checksum "$2")-$(checksum compare/Oracle.java)"
  fi
  if [[ -s "${kept}" ]]; then
    note=' (kept answer)'
    cp "${kept}" "${out}/shark"
    return
  fi
  java -cp "${classpath}" compare/Oracle.java "$1" "$2" \
    >"${out}/shark" 2>"${out}/error" || return
  if [[ -n "${kept}" && -s "${out}/shark" ]]; then
    # A run that is stopped here must not leave half an answer under that name.
    cp "${out}/shark" "${kept}.part.$$" && mv "${kept}.part.$$" "${kept}"
  fi
}

samples=()
while read -r _ name || [[ -n "${name}" ]]; do
  if [[ "${name}" == *.hprof ]]; then
    samples+=("${cache}/dumps/${name}")
  fi
done <compare/SHA256SUMS
((${#samples[@]} > 0)) || { echo "compare/SHA256SUMS lists no heap dump" >&2; exit 1; }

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
    if ! ask_shark "${mode}" "${file}"; then
      echo "FAILED     ${label}: the oracle failed"
      head -n 5 "${out}/error"
    elif ! ./hematoma "${mode}" "${file}" >"${out}/hematoma" 2>"${out}/error"; then
      echo "FAILED     ${label}: hematoma failed${note}"
      head -n 5 "${out}/error"
    elif [[ ! -s "${out}/shark" || ! -s "${out}/hematoma" ]]; then
      echo "DIFFERENT  ${label}: empty output${note}"
    elif cmp -s "${out}/shark" "${out}/hematoma"; then
      echo "same       ${label}${note}"
      same=$((same + 1))
    else
      echo "DIFFERENT  ${label} (< Shark, > hematoma)${note}"
      # diff exits 1 when the files differ, which is expected here.
      { diff "${out}/shark" "${out}/hematoma" || true; } | head -n 6
    fi
  done
done

echo "${same} of ${total} the same"
((total > 0 && same == total))
