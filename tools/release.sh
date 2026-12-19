#!/usr/bin/env bash
# Tags the version that 'just pre-release' prepared. The tag starts release.yml on GitHub.
# A published Go version can't be changed, so this checks everything it can and then asks.

set -euo pipefail

fail() {
    echo "release: $*" >&2
    exit 1
}

commit() {
    jj log --no-graph -r "$1" -T commit_id
}

jj git fetch

changes=$(jj diff --summary)
[ -z "$changes" ] || fail "the working copy has changes:"$'\n'"$changes"

trunk=$(commit 'trunk()')
parent=$(commit '@-')
[ "$parent" = "$trunk" ] || fail "not on trunk(); merge the release notes, then run 'jj new main'"

version=$(changie latest)
[ "$version" != v0.0.0 ] && [ -s ".changes/$version.md" ] ||
    fail "no version is prepared; run 'just pre-release <major|minor|patch>' and merge the result"
grep -qF "## [${version#v}]" CHANGELOG.md || fail "CHANGELOG.md has no entry for $version"

# GitHub's answers go into variables first, so that a failed request stops the script.
tag=$(jj tag list "$version" 2>/dev/null)
[ -z "$tag" ] || fail "the tag $version already exists here"
tags=$(gh api "repos/{owner}/{repo}/git/matching-refs/tags/$version" --jq '.[].ref')
if grep -qxF "refs/tags/$version" <<<"$tags"; then
    fail "the tag $version already exists on GitHub"
fi
if compgen -G '.changes/unreleased/*.yaml' >/dev/null; then
    ls .changes/unreleased/*.yaml >&2
    fail "these changes were merged after the notes for $version; add them to .changes/$version.md" \
        "by hand, delete the fragments, run 'changie merge', and merge the result"
fi

# The workflow's run exists as soon as CI starts; its "ci" check only appears when the other jobs end.
runs=$(gh api "repos/{owner}/{repo}/actions/workflows/ci.yml/runs?head_sha=$trunk" \
    --jq '.workflow_runs[] | .conclusion // .status')
case $(sort -u <<<"$runs") in
    success) ;;
    "") fail "CI hasn't run on ${trunk:0:12}" ;;
    *queued* | *in_progress* | *waiting* | *pending* | *requested*)
        fail "CI is still running on ${trunk:0:12}" ;;
    *) fail "CI failed on ${trunk:0:12}: ${runs//$'\n'/, }" ;;
esac

echo
echo "Version: $version"
jj log --no-graph -r "$trunk" -T '"Commit:  " ++ commit_id.short() ++ " " ++ description.first_line() ++ "\n"'
read -r -p "Publish? This can't be undone. [y/N] " answer || true
case $answer in
    y | yes) ;;
    *) fail "not published" ;;
esac

jj tag set "$version" -r "$trunk"
if ! jj git push --tag "$version"; then
    jj tag delete "$version"
    fail "could not push the tag; nothing was published"
fi

echo "Pushed $version. GitHub publishes the release from it."
