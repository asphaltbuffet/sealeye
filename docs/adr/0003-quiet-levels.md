# 3. Two levels of quiet

**Decision.** `-q` hides progress and status lines. `-qq` also hides warnings and the text
result. Errors are always shown, and so is JSON when `--json` asks for it.

**Why.** There are two reasons to ask for quiet. One is to keep the result without the
commentary, which is `-q`. The other is a script that only wants the exit code, which is
`-qq`. Someone who passes `--json` wants the JSON, so quiet doesn't remove it. Questions are
always shown, because a hidden question looks like a program that has stopped.

**Rejected.**

- *One level.* It can serve only one of the two needs.
- *Hiding errors at `-qq`.* The exit code says that something failed, but not what. A script
  that doesn't want the message can redirect stderr.
