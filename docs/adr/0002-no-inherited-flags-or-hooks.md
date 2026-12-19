# 2. No inherited flags, and one hook

**Decision.** A command accepts the flags it declares and the built-in ones, nothing else.
Commands that share flags embed a struct and call a shared function. `App.Around` is the only
hook, and it wraps every run.

**Why.** When flags are inherited, a command can read a flag that nobody declared, or ignore
one that it accepts, and nothing reports the mistake. With every flag declared next to the
field it fills, the compiler and `App.Check` can see all of them. Chains of before and after
hooks hide what a command does and in which order; one wrapper covers logging, locking and
cleanup.

**Rejected.**

- *Persistent flags on groups*, for the reason above.
- *Before and after hooks on each command.* Call a function from `Run` instead.
