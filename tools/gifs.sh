#!/usr/bin/env bash
# Records the pictures in docs/images again, but only those whose inputs changed
# since the picture was last recorded. vhs doesn't make the same file twice, so
# recording everything would show a change in every picture on every run.
#
# Each recording leaves docs/images/NAME.recorded behind. A picture that comes out
# the same would otherwise leave no trace, and be recorded again at every run.
#
# Run it as: just gifs      FORCE=1 just gifs records all of them.

set -euo pipefail

# What the pictures show: the example, and the library files that decide how
# output looks. Add a file here when a picture starts to depend on it.
shared='glob:"examples/harbor/*.go" | glob:"charmui/*.go" | glob:"go.sum"'
for file in errors help io output display progress prompt rules suggest text ui value complete; do
    shared="$shared | glob:\"$file.go\""
done
# Tests don't change a picture.
shared="($shared) ~ glob:\"**/*_test.go\""

# stale NAME: prints why the picture needs recording, or nothing if it doesn't.
stale() {
    local gif=docs/images/$1.gif stamp=docs/images/$1.recorded tape=docs/tapes/$1.tape
    local inputs="($shared) | glob:\"$tape\""
    local newest

    if [ -n "${FORCE:-}" ]; then
        echo "forced"
        return
    fi

    if [ ! -e "$gif" ]; then
        echo "no picture yet"
        return
    fi

    # Commits, the working copy included, that changed an input after the last one
    # that recorded the picture. A picture committed with the change it shows counts
    # as up to date.
    newest=$(jj log --no-graph -r "(::@ & files($inputs)) ~ ::heads(::@ & files(\"$gif\" | \"$stamp\"))" \
        -T 'change_id.shortest(8) ++ " " ++ if(description.first_line(), description.first_line(), "uncommitted") ++ "\n"' | head -n 1)
    if [ -n "$newest" ]; then
        echo "an input changed in $newest"
    fi
}

jobs=""
for tape in docs/tapes/*.tape; do
    name=$(basename "$tape" .tape)
    reason=$(stale "$name")
    if [ -z "$reason" ]; then
        echo "gifs: $name is up to date"
        continue
    fi

    echo "gifs: recording $name ($reason)"
    vhs --quiet "$tape" &
    jobs="$jobs $!:$name"
done

failed=""
for job in $jobs; do
    if wait "${job%%:*}"; then
        date -u +%Y-%m-%dT%H:%M:%SZ >"docs/images/${job#*:}.recorded"
    else
        failed=1
    fi
done

[ -z "$failed" ] || {
    echo "gifs: vhs failed" >&2
    exit 1
}
