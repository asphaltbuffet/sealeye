#!/bin/bash
# Checks that harbor's completion works in bash 3.2, which macOS ships as /bin/bash.
# Run it with harbor on PATH: /bin/bash tools/check-bash32.sh
# ANY_BASH=1 allows another version, to try this script elsewhere.

set -eu

fail() {
    echo "check-bash32: $*" >&2
    exit 1
}

case $BASH_VERSION in
    3.2.*) ;;
    *) [ -n "${ANY_BASH:-}" ] || fail "this is bash $BASH_VERSION, not 3.2" ;;
esac

# Load the script the way the help page says to.
line=$(harbor completion --help | sed -n '/^bash, in/{n;s/^ *//p;}')
[ -n "$line" ] || fail "the help page has no line for bash"
eval "$line"
complete -p harbor >/dev/null 2>&1 || fail "nothing was loaded by: $line"

# Complete "harbor ch" as bash would.
COMP_WORDS=(harbor ch)
COMP_CWORD=1
COMP_LINE="harbor ch"
COMP_POINT=${#COMP_LINE}
COMPREPLY=()
func=$(complete -p harbor | sed 's/.*-F \([^ ]*\).*/\1/')
set +eu # as in an interactive shell
"$func" harbor ch harbor
set -eu

for reply in ${COMPREPLY[@]+"${COMPREPLY[@]}"}; do
    [ "${reply%% *}" = charts ] && exit 0
done
fail "\"harbor ch\" did not offer charts, but: ${COMPREPLY[*]-nothing}"
