# 6. Tools come from the Nix flake, and just runs the tasks

**Decision.** Every development tool comes from the dev shell in `flake.nix`, and `flake.lock`
is the only place that pins them. `just` gives the tasks names and does nothing else. CI enters
the same shell and runs the same recipes.

**Why.** Our other repos keep tool versions in mise and again in their workflows, and the two
drifted apart. With one pin, a check that passes locally runs with the same tools in CI, and
an update is one change to one file.

**Cost.** Contributors need Nix, or must install the tools themselves. nixpkgs can be days
behind a release, so CI looks for vulnerabilities with the newest Go instead of the one in the
shell. Windows has no Nix, so its tests use only Go, in the version that `go.mod` names.

**Rejected.**

- *mise for the tools.* It would be a second set of versions beside the dev shell.
- *mise for the tasks only.* Its main purpose is managing tools, so it invites adding some.
- *Make.* It is made for building files. Naming commands with it needs workarounds.
