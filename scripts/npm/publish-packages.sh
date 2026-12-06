#!/usr/bin/env bash
# publish-packages.sh: publish the npm payloads that build-platform-packages.mjs
# assembled under <npm-dir> (wrapper/ plus platforms/*/), in the order and
# with the dist-tags docs/NPM_PACKAGING.md requires:
#
#   1. every platform payload, under the `platform` dist-tag, never `latest`;
#   2. check that `latest` was not moved onto a platform version;
#   3. confirm every platform version is visible and its tarball downloads;
#   4. the wrapper, which takes `latest`, then confirm it downloads and
#      `latest` is its version.
#
# The package name comes from the assembled wrapper's package.json, so the
# same script publishes @quebragalho/cli.
#
# A version that is already on the registry is skipped, which makes
# re-running a release job that failed halfway safe: the platform payloads
# that went out are not published twice, and the wrapper still follows them.
# Publishes pass --ignore-scripts because the payloads are already assembled
# and verified; nothing should run at pack time.
#
# Usage: scripts/npm/publish-packages.sh <npm-dir>
#
# Auth comes from the environment (npm OIDC trusted publishing in CI).
# QG_NPM_PUBLISH_RETRY_DELAY and QG_NPM_PUBLISH_RETRY_ATTEMPTS override the
# seconds between registry availability lookups (default 20) and lookup count
# (default 46, covering 15 minutes).
set -euo pipefail

fail() {
  echo "::error::$*" >&2
  exit 1
}

npm_dir="${1:-}"
[ -n "$npm_dir" ] || fail "usage: publish-packages.sh <npm-dir>"
wrapper_dir="${npm_dir%/}/wrapper"
[ -f "${wrapper_dir}/package.json" ] || fail "${wrapper_dir}/package.json not found; run build-platform-packages.mjs first"

manifest_field() {
  node -e 'const value = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"))[process.argv[2]]; process.stdout.write(value === undefined ? "" : String(value));' "$1/package.json" "$2"
}

name="$(manifest_field "$wrapper_dir" name)"
version="$(manifest_field "$wrapper_dir" version)"
[ -n "$name" ] && [ -n "$version" ] || fail "${wrapper_dir}/package.json has no name or version"
delay="${QG_NPM_PUBLISH_RETRY_DELAY:-20}"
case "$delay" in
  '' | *[!0-9]*) fail "QG_NPM_PUBLISH_RETRY_DELAY must be a whole number of seconds, got ${delay}" ;;
esac
attempts="${QG_NPM_PUBLISH_RETRY_ATTEMPTS:-46}"
case "$attempts" in
  '' | 0 | *[!0-9]*) fail "QG_NPM_PUBLISH_RETRY_ATTEMPTS must be a positive whole number, got ${attempts}" ;;
esac

# The wrapper pins every platform version exactly, so a wrapper whose aliases
# do not match the payloads beside it would install aliases that 404. Check
# before anything is published.
shopt -s nullglob
platform_dirs=("${npm_dir%/}"/platforms/*/)
shopt -u nullglob
[ "${#platform_dirs[@]}" -gt 0 ] || fail "no platform payloads under ${npm_dir%/}/platforms"
expected_platforms="$(node -e 'const pkg = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8")); process.stdout.write(Object.values(pkg.optionalDependencies || {}).sort().join("\n"));' "${wrapper_dir}/package.json")"
actual_platforms=""
platform_versions=()
for dir in "${platform_dirs[@]}"; do
  dir="${dir%/}"
  platform_name="$(manifest_field "$dir" name)"
  platform_version="$(manifest_field "$dir" version)"
  [ "$platform_name" = "$name" ] || fail "${dir} is ${platform_name}, not ${name}"
  case "$platform_version" in
    "${version}-"*) ;;
    *) fail "${dir} version ${platform_version} is not a platform version of ${name}@${version}" ;;
  esac
  actual_platforms="${actual_platforms}npm:${name}@${platform_version}"$'\n'
  platform_versions+=("$platform_version")
done
actual_platforms="$(printf '%s' "$actual_platforms" | sort)"
if [ "$actual_platforms" != "$expected_platforms" ]; then
  fail "the wrapper's optionalDependencies do not match the platform payloads under ${npm_dir%/}/platforms (wrapper: $(echo "$expected_platforms" | tr '\n' ' '); payloads: $(echo "$actual_platforms" | tr '\n' ' '))"
fi

already_published() {
  [ "$(npm view "${name}@$1" version 2>/dev/null || true)" = "$1" ]
}

command -v curl >/dev/null 2>&1 || fail "curl not found; it is required to verify that published tarballs download"

version_downloadable() {
  local package_version="$1" tarball_url
  already_published "$package_version" || return 1
  tarball_url="$(npm view "${name}@${package_version}" dist.tarball 2>/dev/null || true)"
  [ -n "$tarball_url" ] || return 1
  case "$tarball_url" in
    https://*) ;;
    *) return 1 ;;
  esac
  # --proto and --proto-redir are curl 7.21.0 (2010), a floor every release runner is far above.
  curl -fsSL --proto '=https' --proto-redir '=https' --max-time 30 -o /dev/null "$tarball_url" >/dev/null 2>&1
}

# wait_for_downloadable <success message> <failure message> <version...>
# Polls every pending version on each round so one slow tarball cannot multiply
# the release wait by the number of platform payloads.
wait_for_downloadable() {
  local success_message="$1" failure_message="$2"
  shift 2
  [ "$#" -gt 0 ] || fail "wait_for_downloadable needs at least one version"
  local pending=("$@") next=() package_version attempt=1
  while [ "$attempt" -le "$attempts" ]; do
    next=()
    for package_version in "${pending[@]}"; do
      if ! version_downloadable "$package_version"; then
        next+=("$package_version")
      fi
    done
    if [ "${#next[@]}" -eq 0 ]; then
      echo "$success_message"
      return 0
    fi
    pending=("${next[@]}")
    if [ "$attempt" -lt "$attempts" ]; then
      sleep "$delay"
    fi
    attempt=$((attempt + 1))
  done
  fail "${failure_message}: ${pending[*]}"
}

# publish <dir> <version> [npm publish flags...]
publish() {
  local dir="$1" package_version="$2"
  shift 2
  if already_published "$package_version"; then
    echo "${name}@${package_version} is already on the registry; not publishing it again."
    return 0
  fi
  echo "publishing ${name}@${package_version} from ${dir}"
  (cd "$dir" && npm publish --access public --ignore-scripts "$@")
}

for dir in "${platform_dirs[@]}"; do
  dir="${dir%/}"
  publish "$dir" "$(manifest_field "$dir" version)" --tag platform
done

# Platform versions are semver prereleases of the wrapper version, so a
# platform publish that took `latest` would make a plain install deliver a
# payload with no bin. Stop before the wrapper goes out. A failed lookup is
# tolerated (registry lag, or no `latest` yet on a package's first release):
# failing here would strand the platform payloads without their wrapper.
latest="$(npm view "$name" dist-tags.latest 2>/dev/null || true)"
case "$latest" in
  "${version}-"*)
    fail "dist-tag latest points at platform version ${latest}; a platform publish clobbered it. Fix the dist-tag before publishing the wrapper."
    ;;
esac
echo "dist-tag latest of ${name} is ${latest:-unset} (unchanged by the platform publishes)."

# npm can expose version metadata minutes before the tarball itself downloads.
# The wrapper pins these exact platform versions, so publishing it earlier
# makes a fresh install fail with ETARGET/404 even though `npm view` already
# names the wrapper as latest.
wait_for_downloadable \
  "all platform versions are downloadable." \
  "platform versions are not downloadable yet" \
  "${platform_versions[@]}"

publish "$wrapper_dir" "$version"

wait_for_downloadable \
  "wrapper version ${version} is downloadable." \
  "wrapper version ${version} is not downloadable yet" \
  "$version"

# Registry metadata can lag a publish by several minutes (~150 s observed on
# npmjs.org); retry every 20 s for up to 15 minutes before giving up.
attempt=1
while [ "$attempt" -le "$attempts" ]; do
  latest="$(npm view "$name" dist-tags.latest 2>/dev/null || true)"
  if [ "$latest" = "$version" ]; then
    echo "dist-tag latest of ${name} is ${version}."
    exit 0
  fi
  if [ "$attempt" -lt "$attempts" ]; then
    sleep "$delay"
  fi
  attempt=$((attempt + 1))
done
fail "dist-tag latest of ${name} is ${latest:-unset}, expected ${version} after the wrapper publish."
