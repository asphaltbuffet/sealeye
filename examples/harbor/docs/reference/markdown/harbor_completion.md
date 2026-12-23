# harbor completion

Print a script that lets your shell complete harbor's commands, flags and values.

bash, in \~/.bashrc:

```text
eval "$(harbor completion bash)"
```

zsh, in \~/.zshrc, after compinit:

```text
source <(harbor completion zsh)
```

fish:

```text
harbor completion fish > ~/.config/fish/completions/harbor.fish
```

Packages can install the same scripts as files. The one for zsh is called \_harbor.

## Usage

```text
harbor completion <shell> [flags]
```

## Examples

```sh
harbor completion bash
```

## Arguments

- `<shell>` (One of: `bash`, `zsh`, `fish`)

## Global Flags

- `-h, --help`: show help
- `--plain`: turn off animation and colour
- `-q, --quiet`: show less; repeat to show only errors
- `--version`: show the version

## See Also

- [harbor](harbor.md): watch seals from the harbor
