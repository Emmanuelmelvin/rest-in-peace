# RIP BASIC for VS Code

Editor support for [RIP BASIC](https://github.com/Emmanuelmelvin/rest-in-peace) `.bas` files.

## With the rip CLI: the language server

When `rip` is on your PATH, the extension starts `rip lsp`, the language server built into the CLI. It answers from the compiler itself, so:

- **Errors as you type**, the same ones `rip check` prints, including unsaved changes and errors in other files you have open.
- **Go to definition** for functions, variables, constants and parameters, and across files for names from `IMPORT { … } FROM "./file.bas"`.
- **Hover** with the declaration of any name, the docs of built-ins, keywords and types, and the Go signature of members of imported Go packages (`strings.ToUpper`).
- **Outline** (document symbols): functions, subs, constants, variables, Go imports, routes (grouped under `ROUTE GROUP`) and tests.
- **Completion** of keywords (with block templates), built-ins, the names in scope, names imported from other `.bas` files, `req.` fields and the exported members of imported Go packages.
- **Parameter hints** for built-ins, your functions and Go functions.

Settings:

| Setting | Default | |
|---|---|---|
| `ripBasic.languageServer.enabled` | `true` | Use `rip lsp`. |
| `ripBasic.languageServer.path` | `rip` | The `rip` executable, if it isn't on your PATH. |

The server runs in your workspace folder, so Go packages resolve against its `go.mod`. Its log is in the **RIP BASIC** output panel.

## In both modes

- A ghost file icon: violet for `.bas` files, green for `.test.bas` test files.
- Syntax highlighting for classic (line-numbered) and structured code: keywords, types after `AS`, built-in functions, strings with `$1` SQL placeholders, `REM` and `'` comments, line numbers and `GOTO`/`GOSUB` targets.
- `'` comment toggling, bracket matching and auto-closing, and auto-indent for blocks (`FUNCTION`, `IF … THEN`, `FOR`, `TRY`, `ROUTE GROUP`, `TRANSACTION`, `TEST`, …).

## Without the CLI

If `rip` can't be found, or the server is turned off, the extension falls back to built-in support for the current file:

- Completion for built-in functions, keywords, types after `AS`, HTTP methods after `ROUTE`, log levels after `LOG`, middleware after `USE`, and the functions, variables, constants and imports declared in the current file. At the start of a statement, block keywords also offer a template (`IF …`, `FOR …`, `TRY …`, `ROUTE …`).
- Hover docs for built-ins, keywords, types and names declared in the current file.
- Parameter hints while typing the arguments of a built-in or a function from the current file.
- Classic-only items (`GOTO`, `GOSUB`, `PARAM`, `QUERY`, `HEADER`, `BODY`) are offered only in classic (line-numbered) files, and their hover says so.

Both modes share `src/reference.json`: the hover and completion docs for built-ins, keywords and types. `rip lsp` embeds the same file. The keyword and built-in lists follow `.kiro/steering/language.md`; when that list changes, update `src/reference.json` and the grammar in `syntaxes/ripbasic.tmLanguage.json`. `npm test` checks `reference.json` against the compiler's built-in and type lists.

### Limits of the fallback

The fallback reads one file at a time with pattern matching, so it does not see names imported from other files (beyond their names), member names after `.`, or errors. Install the rip CLI for those.

## About the file icons

The icons are contributed through two languages: `ripbasic` for `.bas` and `ripbasic-test` for `.test.bas`. Both use the same grammar and editing rules; the test language exists only so test files get their own icon. Tools that key on the language ID, such as the language server client, register for both.

Because the icons come from the languages, they show in any file icon theme that has no icon of its own for them, including the default Seti theme. Themes that map `.bas` to their own icon (for example Material Icon Theme) show theirs instead.

If `.bas` files still open as another language, remove any `"*.bas"` entry from `files.associations` in your VS Code settings.

## Test

```sh
npm test
```

The tests run with Node's built-in test runner. To check the language server end to end, build rip and run `node scripts/lsp-smoke.js path/to/rip`.

## Install locally

From this folder:

```sh
npx @vscode/vsce package
code --install-extension rip-basic-0.3.0.vsix
```

Then reload VS Code (**Developer: Reload Window**).
