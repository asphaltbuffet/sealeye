#!/usr/bin/env bash
# Collects the change fragments into release notes for the next version.
# Run it as: just pre-release <major|minor|patch>

set -euo pipefail

fail() {
    echo "pre-release: $*" >&2
    exit 1
}

case ${1:-} in
    major | minor | patch) ;;
    *) fail "usage: just pre-release <major|minor|patch>" ;;
esac

# changie would succeed here and write an empty version.
compgen -G '.changes/unreleased/*.yaml' >/dev/null ||
    fail "no fragments in .changes/unreleased; describe the changes with 'changie new'"

# Another version now would leave this one's changes out of every release on GitHub.
last=$(changie latest)
if [ "$last" != v0.0.0 ] && [ -z "$(jj tag list "$last" 2>/dev/null)" ]; then
    fail "$last is prepared but not tagged; run 'just release' first, or 'jj git fetch' if it was" \
        "released from another computer"
fi

changie batch "$1"
changie merge

version=$(changie latest)
grep -qF "## [${version#v}]" CHANGELOG.md || fail "CHANGELOG.md has no entry for $version"

echo "Prepared $version. Next:"
echo "  1. Open a pull request with .changes/ and CHANGELOG.md."
echo "  2. Once it is merged and CI has passed on main, run 'just release'."
