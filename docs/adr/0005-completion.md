# 5. The program answers when Tab is pressed

**Decision.** The completion scripts are small. At each press of Tab they run the program,
which reads the line with the same parser as a real run and prints what could come next. The
library never opens the config file for this, but an app's `Suggest` function may. File names
are offered only where a flag or argument asks for them with `Files`.

**Why.** Some values are known only at run time, and the best source for the rest is the
declarations that help already uses. Opening a config file at every Tab would be slow, and a
broken file would break completion, so it happens only where an app needs it. Most arguments
aren't files, and offering files for them suggests something wrong.

The scripts don't use `eval`. The line may hold text such as `$(rm x)` that someone is still
typing, and completing it must not run it. So the program takes bash's line apart itself.

**Cost.** Every Tab starts the program, so it must start fast. In bash 3.2, which macOS has,
a script can't turn file names off, so they are offered when there is nothing else.

**Rejected.**

- *Scripts that hold the whole command tree.* They can't offer run-time values, and each
  shell would need its own copy of the parsing rules.
- *Offering file names by default, as Cobra does.* Apps then have to turn it off for nearly
  every command.
