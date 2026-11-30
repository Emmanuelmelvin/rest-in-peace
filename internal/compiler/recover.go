package compiler

import (
	"sort"
	"strings"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/check"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
)

// checkRecovered runs the checker on prog. When the program has syntax
// errors (damaged), its tree is missing the statements the parser abandoned,
// so the checker's view is partial (Requirement 17.1):
//
//   - a diagnostic that mentions a name written on an abandoned statement is
//     dropped, because that statement may well have defined it;
//   - if the checker trips over the partial tree, its diagnostics are dropped
//     and the syntax errors alone are reported, as before.
func checkRecovered(prog *ast.Program, damaged bool) (ds diag.List) {
	if !damaged {
		return check.Check(prog)
	}
	names := map[string]bool{}
	for _, f := range prog.Files {
		for n := range f.Damaged {
			names[n] = true
		}
	}
	defer func() {
		if r := recover(); r != nil {
			if checkPanicked != nil {
				checkPanicked(r)
			}
			ds = nil
		}
	}()
	for _, d := range check.Check(prog) {
		if !mentionsAny(d.Message, names) {
			ds = append(ds, d)
		}
	}
	return ds
}

// checkPanicked, when set (by FuzzCompile), is told about a checker panic on
// a partial tree that checkRecovered would otherwise hide.
var checkPanicked func(r any)

// mentionsAny reports whether msg contains, as a whole word and ignoring
// case, any of names (which are upper case).
func mentionsAny(msg string, names map[string]bool) bool {
	if len(names) == 0 {
		return false
	}
	for _, w := range strings.FieldsFunc(msg, func(r rune) bool { return !isWordRune(r) }) {
		if names[strings.ToUpper(w)] {
			return true
		}
	}
	return false
}

func isWordRune(r rune) bool {
	return r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9'
}

// sortDiagnostics orders diagnostics by file (in the order files first
// appear), then line and column, so syntax and semantic errors from one run
// read top to bottom. Diagnostics at the same position keep their order.
func sortDiagnostics(ds diag.List) diag.List {
	fileOrder := map[string]int{}
	for _, d := range ds {
		if _, ok := fileOrder[d.Pos.File]; !ok {
			fileOrder[d.Pos.File] = len(fileOrder)
		}
	}
	out := append(diag.List(nil), ds...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Pos, out[j].Pos
		if a.File != b.File {
			return fileOrder[a.File] < fileOrder[b.File]
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	return out
}
