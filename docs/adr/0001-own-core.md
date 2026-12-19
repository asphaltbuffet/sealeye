# 1. Build our own core

**Decision.** Sealeye parses command lines, routes commands and writes help itself. It doesn't
depend on Cobra, pflag, Kong or Fang. Commands are structs, as in Cobra, with typed inputs
declared in code.

**Why.** Cobra is the model for how the library feels to use, but building on it would tie us
to its patterns: flags stored on the command, hooks, errors printed in several places, and
tests that have to reset state between runs. Keeping the definition of a command apart from
the state of a run is what makes commands easy to test, and that has to start in the core.

**Rejected.**

- *A toolkit or typed layer on Cobra.* The least work, but it keeps Cobra's patterns.
- *Our own core with struct tags.* Shorter to write, but a mistyped tag still compiles, and
  commands with several argument shapes need a second mechanism.
