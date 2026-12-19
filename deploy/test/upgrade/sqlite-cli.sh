#!/bin/bash
set -euo pipefail
# shellcheck source-path=SCRIPTDIR/../../..
source "$(dirname "${BASH_SOURCE[0]}")/../../../upgrade-from-stock.sh"
# Simulate a missing CLI without ever invoking the host package manager.
apt-get() { echo "$*" >> "${log}"; }
sqlite3() { [[ "$1" == -version ]]; }
read_database_facts() { echo read >> "${log}"; }
print_report() { :; }
log="$(mktemp)"
trap 'rm -f "${log}"' EXIT
HAVE_SQLITE=no
XUI_PROMPT_STDIN=1
rc=0
(ensure_sqlite_cli <<< n) 2>/dev/null || rc=$?
[[ "${rc}" == 30 && ! -s "${log}" ]]
ENGINE=postgres
ensure_sqlite_cli
[[ ! -s "${log}" ]]
ENGINE=sqlite
ensure_sqlite_cli <<< y
[[ "${HAVE_SQLITE}" == yes ]]
ensure_sqlite_cli
[[ "$(cat "${log}")" == $'install -y --no-install-recommends sqlite3\nread' ]]
