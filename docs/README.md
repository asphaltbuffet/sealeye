# Sealeye guides

Start with the [README](../README.md) for a complete command. If you know Cobra, read [Coming from Cobra](cobra.md)
next. After that, these can be read in any order:

1. [Input](input.md): flags, arguments, rules, environment variables and config files
2. [Output](output.md): results as text or JSON, colour, tables, errors and exit codes
3. [Progress](progress.md): spinners, bars, and tasks that run in parallel
4. [Prompts](prompts.md): questions, confirmations and secrets
5. [Testing](testing.md): the `sealeyetest` package
6. [Shipping](shipping.md): help pages, shell completion, the version, a manual page and reference documentation

Most of the code in them comes from [`examples/harbor`](../examples/harbor/README.md), a program you can run.
The [API reference](https://pkg.go.dev/github.com/asphaltbuffet/sealeye) describes every type and function.

The reasons behind the larger decisions are in [`adr/`](adr).
