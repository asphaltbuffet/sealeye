# 4. A display of our own, styled with Lip Gloss

**Decision.** The core draws progress itself: it decides when to draw, erases what it drew
and keeps other output out of the way. How a row looks is up to a `UI`. The one we ship,
`charmui`, uses Lip Gloss for colour. Neither Bubble Tea nor Bubbles is used.

**Why.** Bubble Tea is made for programs that own the terminal. It reads the keyboard,
handles signals and runs its own loop, with the work somewhere else. Here the work runs in
the caller's goroutine, only `Main` handles signals, and a prompt may need the keyboard
while progress is showing. Redrawing a few lines needs none of what Bubble Tea offers.
Programs that want no colour don't link any Charm package.

**Cost.** We maintain the redrawing code. If someone makes the terminal narrower during a
run, the old lines wrap and parts of them can stay on the screen.

**Rejected.**

- *Bubble Tea without input or signals.* Most of it would be turned off, and prompts would
  still have to be fitted around its loop.
- *Charm types in the public API.* A new major version of a Charm package would then be a
  breaking change here.
