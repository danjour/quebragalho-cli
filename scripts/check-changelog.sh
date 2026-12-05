#!/bin/sh
# Fail the release when CHANGELOG.md has no section for the tag version, or
# when the section breaks the docs/RELEASING.md bans that a script can check:
# no PR numbers (#123), no commit hashes (7-40 isolated hex), no authors
# (@usuario). npm scopes (@quebragalho/cli) are not authors and stay allowed.
# What cannot be checked (e.g. "written in PT") stays out on purpose.
# Usage: scripts/check-changelog.sh <versão>   (ex.: 0.0.10, sem o "v")
# Exit 0 when CHANGELOG.md has a line starting with "## <versão> — " followed
# by at least one "- " item before the next "## " line, and none of the
# section lines carries a banned token; exit 1 otherwise.
# POSIX sh: runs on Linux (dash) and macOS (bash as sh).
set -eu

version="${1:?Uso: $0 <versão> (ex.: 0.0.10)}"
if [ ! -f CHANGELOG.md ]; then
	echo "CHANGELOG.md não tem a seção da versão $version" >&2
	exit 1
fi
if ! awk -v version="$version" '
	BEGIN { hdr = "## " version " — "; in_section = 0; items = 0 }
	substr($0, 1, 3) == "## " {
		if (in_section) { exit }
		if (substr($0, 1, length(hdr)) == hdr) { in_section = 1 }
		next
	}
	in_section && substr($0, 1, 2) == "- " { items++ }
	END { exit !(in_section && items > 0) }
' CHANGELOG.md; then
	echo "CHANGELOG.md não tem a seção da versão $version" >&2
	exit 1
fi

# The section body: everything under the version header up to the next "## ".
section=$(awk -v version="$version" '
	BEGIN { hdr = "## " version " — "; in_section = 0 }
	substr($0, 1, 3) == "## " {
		if (in_section) { exit }
		if (substr($0, 1, length(hdr)) == hdr) { in_section = 1 }
		next
	}
	in_section { print }
' CHANGELOG.md)

# docs/RELEASING.md bans PR names, authors and hashes; only the checkable
# shapes below are enforced. Each grep prints the offending lines.
banned=0
if printf '%s\n' "$section" | grep -nE '#[0-9]+' >/dev/null; then
	echo "CHANGELOG.md: seção $version cita número de PR (proibido pelo docs/RELEASING.md):" >&2
	printf '%s\n' "$section" | grep -nE '#[0-9]+' >&2
	banned=1
fi
if printf '%s\n' "$section" | grep -nE '(^|[^0-9A-Za-z_.-])[0-9a-fA-F]{7,40}([^0-9A-Za-z_.-]|$)' >/dev/null; then
	echo "CHANGELOG.md: seção $version cita hash de commit (proibido pelo docs/RELEASING.md):" >&2
	printf '%s\n' "$section" | grep -nE '(^|[^0-9A-Za-z_.-])[0-9a-fA-F]{7,40}([^0-9A-Za-z_.-]|$)' >&2
	banned=1
fi
if printf '%s\n' "$section" | grep -nE '(^|[^0-9A-Za-z_.-])@[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?([^0-9A-Za-z_./-]|$)' >/dev/null; then
	echo "CHANGELOG.md: seção $version cita autor (proibido pelo docs/RELEASING.md):" >&2
	printf '%s\n' "$section" | grep -nE '(^|[^0-9A-Za-z_.-])@[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?([^0-9A-Za-z_./-]|$)' >&2
	banned=1
fi
if [ "$banned" -ne 0 ]; then
	exit 1
fi
exit 0
