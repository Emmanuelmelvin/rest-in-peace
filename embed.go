// Package rip holds assets shared by the rip toolchain.
package rip

import "embed"

// RuntimeFS holds the source of the rt package. The build step copies it into
// every program's build directory, so a program always links the runtime that
// matches the compiler that generated it (design §4.1).
//
//go:embed rt/*.go
var RuntimeFS embed.FS

// GoMod holds the toolchain's own go.mod. runtimeRequires prefers the module
// versions from debug.ReadBuildInfo, and falls back to GoMod when build info
// omits Deps (notably under `go test` on Go 1.24).
//
//go:embed go.mod
var GoMod []byte

// ReferenceJSON is the reference data for built-ins, keywords and types that
// the editor extension shows. The language server (rip lsp) embeds the same
// file, so the editor and the server describe the language the same way.
//
//go:embed editors/vscode/src/reference.json
var ReferenceJSON []byte
