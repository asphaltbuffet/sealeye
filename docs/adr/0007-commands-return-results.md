# 7. A command returns its result

**Decision.** `Run` returns a command's result, and Sealeye prints it. The result's type is the
second type parameter of `Command`. It is a string, a type with a `WriteText` method, or `None`
for a command that has nothing to report.

**Why.** A result that is a value can be printed as text or as JSON, hidden by `-qq`, and
compared in a test. Every command gets that without code of its own. Cobra has no equivalent,
so this is one thing more to learn, but a string is enough for a simple command.

**Cost.** A command without a result still names `None` and returns `sealeye.None{}`.

**Rejected.**

- *Let each command print for itself, as in Cobra.* Each one would then need its own `--json`.
- *A second type, `Action`, for commands without a result.* It saves returning `None`, but giving
  such a command a result later would mean moving it to another type. With one type, you change
  `None` and fix what the compiler points at. It would also be another concept to learn.
