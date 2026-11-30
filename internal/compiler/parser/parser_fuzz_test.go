package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/lexer"
)

// FuzzParse checks that the parser never panics on any token stream the lexer
// accepts, gives every diagnostic a position, and returns a tree whenever it
// reports no errors (Requirement 17.4).
//
//	go test ./internal/compiler/parser -run '^$' -fuzz FuzzParse -fuzztime 30s
func FuzzParse(f *testing.F) {
	for _, src := range fuzzSeeds(f) {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		toks, mode, ds := lexer.Lex("fuzz.bas", src)
		if ds.HasErrors() {
			return
		}
		file, ds := Parse("fuzz.bas", toks, mode)
		for _, d := range ds {
			if d.Pos.File != "fuzz.bas" || d.Pos.Line < 1 || d.Pos.Col < 1 {
				t.Fatalf("diagnostic without a position: %+v", d)
			}
		}
		if !ds.HasErrors() && file == nil {
			t.Fatal("no errors but no tree")
		}
	})
}

// fuzzSeeds returns the golden programs and examples, plus block-structure
// edge cases the parser's recovery has to survive.
func fuzzSeeds(f *testing.F) [][]byte {
	f.Helper()
	seeds := [][]byte{
		nil,
		[]byte("IF x THEN\nPRINT 1\n"),
		[]byte("END IF\nNEXT\nWEND\nLOOP\nEND FUNCTION\n"),
		[]byte("FUNCTION F(\nEND FUNCTION\n"),
		[]byte("PRINT ((((((((((1\n"),
		[]byte("PRINT {\"a\": [1, {\"b\": }]}\n"),
		[]byte("SELECT CASE x\nCASE\nEND SELECT\n"),
		[]byte("10 IF X THEN 20 ELSE\n20 ON X GOTO\n"),
		[]byte("PARALLEL\nTRY\nTRANSACTION\n"),
	}
	root := filepath.Join("..", "..", "..")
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
