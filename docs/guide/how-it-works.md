# How it works

![RIP BASIC compiler pipeline: .bas source, RIP compiler, Go codegen, one static binary](../assets/architecture.jpg)

- **It's a compiler, not an interpreter.** `rip` parses your `.bas` files, checks them and writes Go. Then `go build` makes the binary.
- **One package out.** Every `.bas` module you import compiles into a single `package main`, linked with a small runtime ([`rt/`](https://github.com/Emmanuelmelvin/rest-in-peace/tree/main/rt)) that ships inside the `rip` CLI.
- **Native types where you declare them.** `DIM n AS INTEGER` is a Go `int64`. Untyped values use light runtime helpers.
- **Errors map back to your code.** Every statement emits a Go `//line main.bas:N` directive, so the binary reports your BASIC lines without any source maps.
- **Classic mode is real.** Line-numbered programs compile `GOTO` to Go's own `goto`. Classic handlers take a lock around shared globals, so they stay safe under concurrent requests.

You can read the generated Go in `.rip/build/` in any project after a build.

## Is this a joke?

The theme is. The compiler isn't.

It has a typed AST, a semantic pass that reports every syntax and type error in one run, a taint check for SQL injection, a fuzzed lexer and parser, golden tests from source to HTTP response, and a language server.

BASIC was made to be easy to learn. RIP BASIC keeps that and adds what a backend needs.

## Further reading

- The [grammar](/grammar), in EBNF.
- The full design, in [`.kiro/specs/rip-basic/design.md`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/.kiro/specs/rip-basic/design.md).
- [Benchmarks](/benchmarks), with the setup and caveats.
