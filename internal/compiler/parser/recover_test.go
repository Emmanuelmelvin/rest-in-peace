package parser

import (
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/lexer"
)

func parseRecover(t *testing.T, src string) (*ast.File, diag.List) {
	t.Helper()
	toks, mode, ds := lexer.Lex("r.bas", []byte(src))
	if ds.HasErrors() {
		t.Fatalf("lex: %v", ds)
	}
	return Parse("r.bas", toks, mode)
}

// TestDamagedNames covers Requirement 17.1: the names on an abandoned
// statement are recorded, including on the lines it continued from.
func TestDamagedNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"clean file", "x = 1\nPRINT x\n", nil},
		{"broken expression", "total = price +\nPRINT total\n", []string{"PRICE", "TOTAL"}},
		{"broken header keeps the body", "FUNCTION F(a b)\n  RETURN a\nEND FUNCTION\n", []string{"A", "B", "F"}},
		{"continued line", "cfg = {\n  \"a\": one,\n  \"b\": }\nPRINT cfg\n", []string{"CFG", "ONE"}},
		{"only the broken line", "ok = 1\nbad = ok +\nPRINT ok\n", []string{"BAD", "OK"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ds := parseRecover(t, tc.src)
			if (tc.want == nil) == ds.HasErrors() {
				t.Fatalf("errors = %v, want errors: %v", ds, tc.want != nil)
			}
			var got []string
			for n := range f.Damaged {
				got = append(got, n)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Damaged = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestDeclarationEndsOpenBlocks covers Requirement 17.2: a declaration in
// column 1 closes the blocks a missing closer left open, with one error.
func TestDeclarationEndsOpenBlocks(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		wantErrs  []string // "line: text in the message"
		wantDecls int      // top-level FUNCTION/SUB declarations
	}{
		{
			"missing WEND before FUNCTION",
			"WHILE TRUE\n  PRINT 1\nFUNCTION G()\n  RETURN 1\nEND FUNCTION\n",
			[]string{"1: add WEND to close it before the FUNCTION on line 3"}, 1,
		},
		{
			"missing END FUNCTION before FUNCTION",
			"FUNCTION A()\n  PRINT 1\nSUB B()\nEND SUB\n",
			[]string{"1: add END FUNCTION to close it before the SUB on line 3"}, 2,
		},
		{
			"every open block reports once",
			"FUNCTION A()\n  FOR i = 1 TO 2\n    IF i THEN\nEXPORT FUNCTION B()\nEND FUNCTION\n",
			[]string{"1: END FUNCTION", "2: NEXT", "3: END IF"}, 2,
		},
		{
			"an indented FUNCTION is still a nesting error",
			"WHILE TRUE\n  FUNCTION G()\n  END FUNCTION\nWEND\n",
			[]string{"2: FUNCTION belongs at the top level of the file, not inside WHILE"}, 0,
		},
		{
			"a missing END IF at the end of the file",
			"IF TRUE THEN\n  PRINT 1\n",
			[]string{"1: add END IF to close it"}, 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ds := parseRecover(t, tc.src)
			if len(ds) != len(tc.wantErrs) {
				t.Fatalf("got %d errors, want %d:\n%v", len(ds), len(tc.wantErrs), ds)
			}
			for _, want := range tc.wantErrs {
				line, text, _ := strings.Cut(want, ": ")
				found := false
				for _, d := range ds {
					if strconv.Itoa(d.Pos.Line) == line && strings.Contains(d.Message, text) {
						found = true
					}
				}
				if !found {
					t.Errorf("no error on line %s containing %q; got %v", line, text, ds)
				}
			}
			decls := 0
			for _, s := range f.Body {
				if _, ok := s.(*ast.FuncDecl); ok {
					decls++
				}
			}
			if decls != tc.wantDecls {
				t.Errorf("got %d top-level declarations, want %d", decls, tc.wantDecls)
			}
		})
	}
}
