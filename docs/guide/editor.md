# Editor support

## VS Code

The RIP BASIC extension lives in [`editors/vscode`](https://github.com/Emmanuelmelvin/rest-in-peace/tree/main/editors/vscode). It isn't on the Marketplace yet, so install it from the repository:

```sh
git clone https://github.com/Emmanuelmelvin/rest-in-peace.git
code --install-extension rest-in-peace/editors/vscode/rip-basic-0.4.0.vsix
```

Or in VS Code: **Extensions** → **⋯** → **Install from VSIX…**, and pick the `.vsix` file.

### With `rip` on your PATH

When it can find `rip`, the extension starts `rip lsp`, the language server built into the CLI. It answers from the compiler itself:

- **Errors as you type.** The same ones `rip check` prints, including unsaved changes.
- **Go to definition** for functions, variables, constants and parameters, across files too.
- **Hover** docs for built-ins, keywords and types, and the Go signature of members of imported Go packages.
- **Completion** of keywords (with block templates), built-ins, names in scope, `req.` fields and the members of imported Go packages.
- **Parameter hints** for built-ins, your functions and Go functions.
- **Outline** of functions, routes, tests and imports.

| Setting | Default | |
|---|---|---|
| `ripBasic.languageServer.enabled` | `true` | Use `rip lsp`. |
| `ripBasic.languageServer.path` | `rip` | The `rip` executable, if it isn't on your PATH. |

The server's log is in the **RIP BASIC** output panel.

### Without `rip`

The extension still gives you highlighting, comment toggling, auto-indent for blocks, and completion and hover for built-ins and names in the current file. Install the CLI for errors and cross-file features.

If `.bas` files open as another language, remove any `"*.bas"` entry from `files.associations` in your settings.

## Other editors

`rip lsp` speaks the Language Server Protocol over stdin and stdout, so any LSP client can use it. Point your editor at the command `rip lsp` for files ending in `.bas`.

For syntax highlighting, the TextMate grammar is at [`editors/vscode/syntaxes/ripbasic.tmLanguage.json`](https://github.com/Emmanuelmelvin/rest-in-peace/blob/main/editors/vscode/syntaxes/ripbasic.tmLanguage.json). This site uses it for its code blocks.
