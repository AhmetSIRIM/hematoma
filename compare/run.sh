#!/bin/bash
#
# Runs hematoma and Shark on the same heap dumps and compares what they print.
#
# Usage: compare/run.sh [MODE [FILE...]]
# Without MODE, every mode in the list below runs. FILEs are compared in
# addition to the downloaded sample dumps. Run compare/fetch.sh first.
#
# summary and leaking compare the commands of these names, and analyze compares
# the report with that of shark-cli. paths and labels compare what is behind the
# report in more detail, with the programs compare/probe and compare/label-probe.
#
# With HEMATOMA_ANSWERS set to a folder, Shark's answers are kept there and used
# again for the same dump, mode, version of Shark and program that asked it.

set -euo pipefail

readonly all_modes=(summary leaking analyze paths labels)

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
readonly refused='HEAP ANALYSIS FAILED'
readonly classpath="${cache}/${shark}/lib/*"

checksum() {
  shasum -a 256 <"$1" | cut -d ' ' -f 1
}

# Prints the program that asks Shark for mode $1.
oracle_of() {
  case "$1" in
    analyze) echo "compare/SHA256SUMS" ;; # shark-cli itself, which is listed there
    paths) echo "compare/PathOracle.java" ;;
    labels) echo "compare/LabelOracle.java" ;;
    *) echo "compare/Oracle.java" ;;
  esac
}

# Prints Shark's answer for mode $1 and dump $2.
run_shark() {
  local java=(java -Dfile.encoding=UTF-8 -Duser.language=en -cp "${classpath}")
  case "$1" in
    analyze) "${java[@]}" shark.MainKt --hprof "$2" analyze ;;
    paths) "${java[@]}" "$(oracle_of paths)" --visits "$2" ;;
    # Exit code 1 means that Shark refused the dump, and then the output says so.
    labels) "${java[@]}" "$(oracle_of labels)" "$2" || (($? == 1)) ;;
    *) "${java[@]}" "$(oracle_of "$1")" "$1" "$2" ;;
  esac
}

# Prints hematoma's answer for mode $1 and dump $2.
run_hematoma() {
  case "$1" in
    # Exit code 2 means that hematoma refused the dump, which Shark says in words.
    analyze) ./hematoma analyze "$2" || { (($? == 2)) && echo "${refused}"; } ;;
    paths) "${out}/probe" --visits "$2" ;;
    labels) "${out}/label-probe" "$2" || (($? == 1)) ;;
    *) ./hematoma "$1" "$2" ;;
  esac
}

# Removes the lines from the report in file $1 that tell about the run and not
# about the heap dump. Of a refusal only the first line stays, because the two
# programs give different reasons.
remove_run_details() {
  if grep -qx "${refused}" "$1"; then
    echo "${refused}" >"$1"
    return
  fi
  sed -E '/^METADATA$/,$ {
    /^(Stats|Analysis duration): /d
    /^Heap dump (file path|timestamp|duration|file): /d
  }' "$1" >"$1.part"
  mv "$1.part" "$1"
}

# Writes Shark's answer for mode $1 and dump $2 to ${out}/shark.
ask_shark() {
  local kept=''
  note=''
  if [[ -n "${answers}" ]]; then
    kept="${answers}/$1-${shark}-$(checksum "$2")-$(checksum "$(oracle_of "$1")")"
  fi
  if [[ -s "${kept}" ]]; then
    note=' (kept answer)'
    cp "${kept}" "${out}/shark"
    return
  fi
  run_shark "$1" "$2" >"${out}/shark" 2>"${out}/error" || return
  if [[ -n "${kept}" && -s "${out}/shark" ]]; then
    # A run that is stopped here must not leave half an answer under that name.
    cp "${out}/shark" "${kept}.part.$$" && mv "${kept}.part.$$" "${kept}"
  fi
}

# Succeeds if both gave the same answer for mode $1.
same_answers() {
  if [[ "$1" == analyze ]]; then
    remove_run_details "${out}/shark"
    remove_run_details "${out}/hematoma"
  fi
  cmp -s "${out}/shark" "${out}/hematoma"
}

samples=()
while read -r _ name || [[ -n "${name}" ]]; do
  if [[ "${name}" == *.hprof ]]; then
    samples+=("${cache}/dumps/${name}")
  fi
done <compare/SHA256SUMS
((${#samples[@]} > 0)) || { echo "compare/SHA256SUMS lists no heap dump" >&2; exit 1; }

out="$(mktemp -d)"
trap 'rm -rf "${out}"' EXIT

blood build -o hematoma
blood build probe.main -o "${out}/probe"
blood build label_probe.main -o "${out}/label-probe"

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
    elif ! run_hematoma "${mode}" "${file}" >"${out}/hematoma" 2>"${out}/error"; then
      echo "FAILED     ${label}: hematoma failed${note}"
      head -n 5 "${out}/error"
    elif [[ ! -s "${out}/shark" || ! -s "${out}/hematoma" ]]; then
      echo "DIFFERENT  ${label}: empty output${note}"
    elif same_answers "${mode}"; then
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
