# 8. Files is our own small interface

**Decision.** A command reads and writes files through `Files`, an interface that Sealeye owns.
It has five methods: `Open`, `Create`, `Stat`, `Remove` and `MkdirAll`. They take absolute paths,
and `IO` joins a relative path onto the working directory first. `main.go` supplies one backed
by `os`, and `sealeyetest` supplies one in memory.

**Why.** Only `main.go` may touch the process, so a command needs something to open files
through that a test can fake. A small interface is cheap to implement, and the fake can behave
as `os` does. A command that fails in a test then fails on disk too.

**Cost.** Handler authors learn one more type, and `Files` does not plug into code that expects
an `fs.FS` or an afero filesystem. An adapter is a few lines if someone needs one.

**Rejected.**

- *`fs.FS`.* It is read-only, and a `File` that treats `-` as stdout, or `completion install`,
  has to create files.
- *Afero.* Its interfaces are far larger than we need, its in-memory filesystem lets `Create`
  succeed without a parent directory, and every app would depend on its version and its
  breaking changes. Viper already pulls it in, so `viperconfig` can adapt `Files` to it when
  config discovery needs that.
