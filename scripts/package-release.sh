#!/usr/bin/env bash
# Builds hematoma from the source folder for one system and packs it with its licenses.
# Usage: package-release.sh SOURCE TARGET, where TARGET is a target of `blood build`.
set -euo pipefail

source="$(cd "${1:?usage: package-release.sh SOURCE TARGET}" && pwd)"
target="${2:?usage: package-release.sh SOURCE TARGET}"
name="hematoma-${target}"
out="${PWD}/${name}"

if [[ "${target}" == linux-x64 ]]; then
  BLOOD_CC="$(cd "$(dirname "$0")" && pwd)/older-linux/link-for-older-glibc"
  export BLOOD_CC
fi

mkdir -p "${out}/licenses/blood"
(cd "${source}" && blood build --target "${target}" -o "${out}/hematoma")
if [[ "${target}" == linux-* ]] && readelf --version-info "${out}/hematoma" | grep GLIBC_ABI_DT_RELR; then
  echo "this program would not start on systems with glibc before 2.36" >&2
  exit 1
fi

cp "${source}/LICENSE" "${out}/"
cp "${source}"/licenses/* "${out}/licenses/"
# The program holds parts of Blood's standard library.
version="$(sed -n 's/^ *toolchain: "\(.*\)",\{0,1\}$/\1/p' "${source}/workspace.blood")"
toolchain="${HOME}/.blood/toolchains/v${version}"
cp "${toolchain}/LICENSE" "${toolchain}/THIRD-PARTY-NOTICES.md" "${toolchain}/UNICODE-LICENSE.txt" "${out}/licenses/blood/"

tar -czf "${name}.tar.gz" "${name}"
