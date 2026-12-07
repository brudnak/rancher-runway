#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/app-bundle-utils.sh
source "${repo_root}/scripts/app-bundle-utils.sh"
app_name="${RANCHER_RUNWAY_APP_NAME:-${HA_RANCHER_APP_NAME:-Rancher Runway}}"
install_dir="${RANCHER_RUNWAY_INSTALL_DIR:-${HA_RANCHER_INSTALL_DIR:-/Applications}}"
source_app="${repo_root}/desktop/wails/build/bin/${app_name}.app"
target_app="${install_dir}/${app_name}.app"

if [[ "${app_name}" == "Rancher Runway" ]] && command -v brew >/dev/null 2>&1; then
  caskroom="$(brew --caskroom)"
  for receipt in "${caskroom}"/rancher-runway/*/"Rancher Runway.app"; do
    if [[ -L "${receipt}" && ( "${receipt}" -ef "${target_app}" || "$(readlink "${receipt}")" == "${target_app}" ) ]]; then
      echo "Homebrew manages ${target_app}. Use brew upgrade --cask brudnak/tap/rancher-runway for the release or make app for a development build." >&2
      exit 1
    fi
  done
fi

"${repo_root}/scripts/build-wails-app.sh"

if [[ ! -d "${source_app}" ]]; then
  echo "Built Wails app was not found at ${source_app}" >&2
  exit 1
fi

mkdir -p "${install_dir}"
if [[ -L "${target_app}" || ( -e "${target_app}" && ! -d "${target_app}" ) ]]; then
  echo "Refusing to replace non-app file at ${target_app}" >&2
  exit 1
fi

if [[ -d "${target_app}" ]]; then
  if [[ "${app_name}" == "Rancher Runway" ]] && ! rancher_runway_is_app "${target_app}"; then
    echo "Refusing to replace unrecognized bundle: ${target_app}" >&2
    exit 1
  fi
  echo "Replacing existing ${target_app}"
else
  echo "Installing new ${target_app}"
fi

stage="$(mktemp -d "${install_dir}/.runway-install.XXXXXXXX")"
temp_app="${stage}/incoming.app"
previous_app="${stage}/previous.app"
cleanup_stage() {
  if [[ -d "${previous_app}" ]]; then
    if [[ ! -e "${target_app}" && ! -L "${target_app}" ]]; then
      mv "${previous_app}" "${target_app}"
    elif [[ -d "${temp_app}" ]]; then
      echo "Previous app retained at ${previous_app}" >&2
      return
    else
      rancher_runway_remove_app_tree "${previous_app}"
    fi
  fi
  rancher_runway_remove_app_tree "${temp_app}"
  rmdir "${stage}"
}
trap cleanup_stage EXIT
if command -v ditto >/dev/null 2>&1; then
  ditto "${source_app}" "${temp_app}"
else
  cp -R "${source_app}" "${temp_app}"
fi

if [[ "${app_name}" == "Rancher Runway" ]] && ! rancher_runway_is_app "${temp_app}"; then
  echo "The staged app is incomplete: ${temp_app}" >&2
  exit 1
fi
if [[ -d "${target_app}" ]]; then
  mv "${target_app}" "${previous_app}"
fi
mv "${temp_app}" "${target_app}"
touch "${target_app}"

if command -v xattr >/dev/null 2>&1; then
  xattr -dr com.apple.quarantine "${target_app}" 2>/dev/null || true
fi

echo "Installed ${target_app}"
echo "Double-click it to open the native Rancher Runway control panel."

if [[ "${RANCHER_RUNWAY_KEEP_WAILS_BUILD_APP:-${HA_RANCHER_KEEP_WAILS_BUILD_APP:-}}" != "1" ]]; then
  rancher_runway_remove_app_tree "${source_app}"
  echo "Removed build copy ${source_app}"
fi

if [[ "${app_name}" == "Rancher Runway" ]]; then
  rancher_runway_clean_duplicates "${target_app}"
fi
