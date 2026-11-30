package compiler

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/check"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/codegen"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/lexer"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/parser"
)

// FuzzCompile runs one file through every in-memory stage, lex → parse →
// check → codegen (without go build), and checks that none of them panics,
// that every diagnostic has a position, and that the generated Go always parses
// (Requirement 17.4). Code generation runs
// with and without the playground's loop guards.
//
// Files with an IMPORT are skipped once parsed: a .bas import needs other files
// on disk, and IMPORT … FROM GO loads Go packages, which is far too slow for a
// fuzz loop. Both are covered by the golden suite.
//
//	go test ./internal/compiler -run '^$' -fuzz FuzzCompile -fuzztime 30s
func FuzzCompile(f *testing.F) {
	for _, src := range fuzzSeeds(f) {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		const name = "main.bas"
		toks, mode, ds := lexer.Lex(name, src)
		if ds.HasErrors() {
			return
		}
		file, pds := parser.Parse(name, toks, mode)
		if len(file.Imports) > 0 {
			return
		}
		prog := &ast.Program{Entry: name, Files: []*ast.File{file}}
		if pds.HasErrors() {
			// The checker still runs on what parsed (Requirement 17.1). The
			// compiler hides a checker panic on a partial tree; here it fails.
			checkPanicked = func(r any) { t.Fatalf("checker panicked on a tree with syntax errors: %v", r) }
			defer func() { checkPanicked = nil }()
			requirePositions(t, name, checkRecovered(prog, true))
			return
		}
		ds = check.Check(prog)
		requirePositions(t, name, ds)
		if ds.HasErrors() {
			return
		}
		for _, guard := range []bool{false, true} {
			files, ds := codegen.Generate(prog, codegen.Options{Guard: guard})
			requirePositions(t, name, ds)
			if !ds.HasErrors() && len(files) == 0 {
				t.Fatalf("guard=%v: no errors but no Go files", guard)
			}
		}
	})
}

// requirePositions fails on any INTERNAL diagnostic (codegen reports Go that
// does not parse this way, so it is always a compiler bug) and on any
// diagnostic without a position.
func requirePositions(t *testing.T, name string, ds diag.List) {
	t.Helper()
	for _, d := range ds {
		if d.Kind == "INTERNAL" {
			t.Fatalf("compiler bug: %s", d)
		}
		if d.Pos.File != name || d.Pos.Line < 1 {
			t.Fatalf("diagnostic without a position: %+v", d)
		}
	}
}

// fuzzSeeds returns the golden programs and examples.
func fuzzSeeds(f *testing.F) [][]byte {
	f.Helper()
	seeds := [][]byte{
		[]byte("ROUTE GET \"/x\" CALL F\nSERVE\nFUNCTION F(req)\nRETURN req.params.id + 1\nEND FUNCTION\n"),
		[]byte("10 GOSUB 30\n20 END\n30 RETURN\n"),
		[]byte("SHARED DIM n AS INTEGER\nSPAWN F()\nEVERY 10 CALL F\nSUB F()\nn = n + 1\nEND SUB\n"),
	}
	root := filepath.Join("..", "..")
	for _, pattern := range []string{"testdata/golden/*/*.bas", "examples/*.bas", "examples/*/*.bas", "examples/*/tests/*.bas"} {
		paths, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			f.Fatal(err)
		}
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				f.Fatal(err)
			}
			seeds = append(seeds, src)
		}
	}
	if len(seeds) < 100 {
		f.Fatalf("found only %d seeds; are the golden programs missing?", len(seeds))
	}
	return seeds
}
