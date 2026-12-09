#!/usr/bin/env bash
set -euo pipefail

app_path="$1"
minimum_version="$2"
shift 2 # Remaining arguments select the same signing identity as the app.

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
app_name="$(basename "${app_path}" .app)"
architectures="$(lipo -archs "${app_path}/Contents/MacOS/${app_name}")"
work="$(mktemp -d "${TMPDIR:-/tmp}/runway-swift.XXXXXX")"
trap 'rm -rf "${work}"' EXIT

library_name="libRunwayDesktop.dylib"
library_path="${app_path}/Contents/Frameworks/${library_name}"
slices=()
for arch in ${architectures}; do
  slice="${work}/${arch}.dylib"
  xcrun --sdk macosx swiftc -O -emit-library -module-name RunwayDesktop \
    -target "${arch}-apple-macosx${minimum_version}" \
    -module-cache-path "${SWIFT_MODULECACHE_PATH:-${work}/modules}" \
    -Xlinker -install_name -Xlinker "@rpath/${library_name}" \
    "${repo_root}/desktop/macos/WorkspacePicker.swift" -o "${slice}"
  slices+=("${slice}")
done
mkdir -p "$(dirname "${library_path}")"
if [[ ${#slices[@]} -eq 1 ]]; then
  mv "${slices[0]}" "${library_path}"
else
  lipo -create -output "${library_path}" "${slices[@]}"
fi
codesign "$@" "${library_path}"
codesign --verify --strict "${library_path}"
