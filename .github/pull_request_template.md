## Linked issues

<!--
`Closes #N` for each issue this PR resolves (one per line, so GitHub auto-closes them).
`Refs #N` for related issues it does not resolve. Write N/A if there are none.
-->

## Summary

<!--
What this PR does and WHY, in 2-5 sentences. Lead with the problem or motivation;
the diff already shows what changed. Link the design discussion or ADR if there is one.
-->

## Changes

<!--
Bullets grouped by behaviour or component, not by file. Bold a short label per bullet.
Call out anything users can notice (the Go API, help pages, output, exit codes, completion scripts).
-->

## How was this tested

<!--
Exact commands run and their real results (counts, exit status), not "tests pass".
Name new or changed tests. List manual checks as `- [x]` done / `- [ ]` not done.
-->

## Risk & compatibility

<!--
Breaking changes, and how to roll back. State explicitly:
- changes to the exported Go API
- changes to what goes to stdout, with or without `--json`
- a newer minimum Go version in go.mod
Write N/A if none apply.
-->

## Reviewer focus

<!--
Where you are least confident, inputs or edge cases your tests do not cover,
and judgment calls you made that a reviewer might decide differently.
-->

## Out of scope / follow-ups

<!--
What was deliberately left out and why, with links to issues tracking it.
Deferred work is filed as an issue, never left as a TODO in code. Write N/A if none.
-->

## Checklist

- [ ] Title follows conventional commits (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `build:`, `ci:`, `chore:`)
- [ ] `just dev` passes
- [ ] `changie new` fragment added, or not needed because: <!-- e.g. docs-only, test-only, CI-only -->
- [ ] Ran `just gifs` and committed `docs/images`, or harbor's help pages, output and flags are unchanged
- [ ] README.md, `docs/`, `GLOSSARY.md` and ADRs updated where behaviour or terminology changed (or N/A)
- [ ] Deferred work tracked as GitHub issues, not TODOs
