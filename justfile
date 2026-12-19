# Tools come from flake.nix. just only runs tasks.

set shell := ["bash", "-euo", "pipefail", "-c"]

# List the recipes
default:
    @just --list

# Run the linters, then the tests
dev: lint test

# Build everything, and harbor into bin/
build:
    go build ./...
    go build -o bin/harbor ./examples/harbor

# Run the tests with the race detector
test:
    mkdir -p bin
    gotestsum -- -race -covermode=atomic -coverprofile=bin/coverage.out ./...

# Run the tests, then show the coverage
cover: test
    go tool cover -html=bin/coverage.out -o bin/coverage.html
    go tool cover -func=bin/coverage.out

# Run the linters and format checks; changes nothing
lint:
    golangci-lint config verify
    golangci-lint run
    actionlint
    shellcheck tools/*.sh
    go mod tidy -diff
    alejandra --check --quiet flake.nix
    just --fmt --check

# Fix what the Go linters can fix
lint-fix:
    golangci-lint run --fix

# Format Go, Nix and this file
fmt:
    golangci-lint fmt
    alejandra --quiet flake.nix
    just --fmt

# Tidy go.mod and go.sum
mod-tidy:
    go mod tidy

# Update the Go dependencies
update-deps:
    go get -u -t ./...
    go mod tidy

# Record the pictures in docs/images
gifs: build
    #!/usr/bin/env bash
    set -euo pipefail
    pids=""
    for tape in docs/tapes/*.tape; do vhs --quiet "$tape" & pids="$pids $!"; done
    for pid in $pids; do wait "$pid" || exit 1; done

# Collect the release notes; bump is major, minor or patch
pre-release bump:
    tools/pre-release.sh {{ quote(bump) }}

# Tag and publish the prepared version
release:
    tools/release.sh
