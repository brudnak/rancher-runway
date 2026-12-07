#!/usr/bin/env bash

# Remove only a concrete macOS app bundle (or this installer's temporary app
# bundle) after restoring owner write/execute access to its directories.
# Packaged Rancher Runway runtimes are intentionally read-only, and plain
# `rm -rf` cannot traverse those directories on macOS.
rancher_runway_remove_app_tree() {
  local app_path="${1:-}"
  local app_basename

  if [[ -z "${app_path}" || "${app_path}" != /* || "${app_path}" == "/" ]]; then
    echo "Refusing to remove unsafe app bundle path: ${app_path:-<empty>}" >&2
    return 1
  fi

  app_basename="${app_path##*/}"
  if [[ ! "${app_basename}" =~ \.app$ && ! "${app_basename}" =~ ^\..+\.app\.tmp\.[0-9]+$ ]]; then
    echo "Refusing to remove non-app bundle path: ${app_path}" >&2
    return 1
  fi

  if [[ -L "${app_path}" ]]; then
    echo "Refusing to remove app bundle symlink: ${app_path}" >&2
    return 1
  fi
  if [[ ! -e "${app_path}" ]]; then
    return 0
  fi
  if [[ ! -d "${app_path}" ]]; then
    echo "Refusing to remove non-directory app bundle path: ${app_path}" >&2
    return 1
  fi

  # Directory permissions control unlinking. `find` does not follow internal
  # symlinks, so an app bundle cannot make an external target writable.
  find "${app_path}" -type d -exec chmod u+rwx {} +
  rm -rf -- "${app_path}"
}

# Check identity before an installer takes ownership of an existing bundle.
rancher_runway_is_app() {
  local app="$1" plist="$1/Contents/Info.plist"
  [[ -d "${app}" && ! -L "${app}" && ! -L "${app}/Contents" &&
     -f "${plist}" && ! -L "${plist}" &&
     -f "${app}/Contents/MacOS/Rancher Runway" && -x "${app}/Contents/MacOS/Rancher Runway" ]] &&
    [[ "$(plutil -extract CFBundleIdentifier raw -o - "${plist}" 2>/dev/null)" == "${2:-com.brudnak.rancher-runway}" ]]
}

rancher_runway_clean_duplicates() {
  local canonical="$1" dir="${1%/*}" expected_id="${2:-com.brudnak.rancher-runway}" recovery_dir="${3:-}" app name
  [[ "${canonical##*/}" == "Rancher Runway.app" ]] || return 0
  rancher_runway_is_app "${canonical}" "${expected_id}" || return 1
  for app in "${dir}"/"Rancher Runway "*".app" "${dir}"/".Rancher Runway.before-onboarding-"*".app"; do
    name="${app##*/}"
    case "${name}" in
      "Rancher Runway Dev.app"|"Rancher Runway copy.app") ;;
      *)
        [[ "${name}" =~ ^Rancher\ Runway\ (copy\ )?[0-9]+\.app$ ||
           "${name}" =~ ^\.Rancher\ Runway\.before-onboarding-[0-9]{8}T[0-9]{6}Z\.app$ ]] || continue ;;
    esac
    rancher_runway_is_app "${app}" "${expected_id}" || continue
    echo "Removing previous Runway bundle: ${app}"
    if [[ -n "${recovery_dir}" ]]; then
      # Homebrew retains its private staging directory if the install fails.
      [[ -d "${recovery_dir}" && ! -e "${recovery_dir}/${name}" && ! -L "${recovery_dir}/${name}" ]] || return 1
      mv "${app}" "${recovery_dir}/${name}" || return 1
    else
      rancher_runway_remove_app_tree "${app}" || return 1
    fi
  done
}

# Homebrew runs this copy from the incoming bundle, whose ID is configurable.
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  set -euo pipefail
  expected_id="$(plutil -extract CFBundleIdentifier raw -o - "$(dirname "$0")/../Info.plist")"
  [[ -n "${expected_id}" ]]
  case "${1:-}" in
    verify) rancher_runway_is_app "$2" "${expected_id}" || { echo "Unrecognized Runway bundle: $2" >&2; exit 1; } ;;
    cleanup) rancher_runway_clean_duplicates "$2" "${expected_id}" "$3" ;;
    *) exit 2 ;;
  esac
fi
