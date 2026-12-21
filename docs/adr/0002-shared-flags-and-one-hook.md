# 2. Shared flags reach only the commands that embed them, and one hook

**Decision.** A command accepts its own flags and the built-in ones. It also accepts the shared
flags of the app and of each group above it, when its input embeds their struct. Nothing else.
`App.Shared` and `Group.Shared` declare shared flags with `sealeye.Share`. `App.Around` is the
only hook. It wraps every run.

**Why.** When a command inherits flags, it can read a flag that nobody declared, or ignore one
that it accepts. Nothing reports the mistake. A shared flag avoids both.

The command embeds the struct that the flag fills, so the type says which commands use it. A
command that doesn't embed the struct rejects the flag. `App.Check` sees every flag and reports
names that clash.

Chains of before and after hooks hide what a command does and in which order. One wrapper
covers logging, locking and cleanup.

**Before.** This decision first said that commands share flags by embedding a struct and
calling a shared function from each `Input`. That repeated the call in every command. A flag
also could not come before the command's name. Issue #7 replaced it with `Shared`.

**Rejected.**

- *Persistent flags on groups*, which reach every command below, for the reason above.
- *Shared values in `App.Around`.* It wraps every command, including those that don't embed
  the struct. A command calls a method on the shared struct instead.
- *Before and after hooks on each command.* Call a function from `Run` instead.
