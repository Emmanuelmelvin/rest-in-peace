package lexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// FuzzLex checks that the lexer never panics, always ends with EOF, and gives
// every diagnostic a position in the file (Requirement 17.4).
//
//	go test ./internal/compiler/lexer -run '^$' -fuzz FuzzLex -fuzztime 30s
func FuzzLex(f *testing.F) {
	for _, src := range fuzzSeeds(f) {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		toks, _, ds := Lex("fuzz.bas", src)
		for _, d := range ds {
			if d.Pos.File != "fuzz.bas" || d.Pos.Line < 1 || d.Pos.Col < 1 {
				t.Fatalf("diagnostic without a position: %+v", d)
			}
		}
		if ds.HasErrors() {
			return
		}
		if len(toks) == 0 || toks[len(toks)-1].Kind != token.EOF {
			t.Fatalf("token stream does not end with EOF: %v", toks)
		}
	})
}

// fuzzSeeds returns the golden programs and examples, plus a few edge cases.
func fuzzSeeds(f *testing.F) [][]byte {
	f.Helper()
	seeds := [][]byte{
		nil,
		[]byte("\"unterminated"),
		[]byte("10 GOTO 10\n10 PRINT 1\n"),
		[]byte("PRINT 1e999999 + 0x + 1.2.3\n"),
		[]byte("REM\r\n'\r\n\t\x00\xff\xfe"),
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
