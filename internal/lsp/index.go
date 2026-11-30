package lsp

import (
	"strings"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

type symKind int

const (
	symFunction symKind = iota
	symSub
	symConst
	symVar
	symParam
	symGoPackage // IMPORT x FROM GO "…"
	symGoName    // IMPORT { Name } FROM GO "…"
)

// symbol is one declared name.
type symbol struct {
	name     string    // canonical (upper case)
	written  string    // as written at the declaration
	kind     symKind   //
	pos      token.Pos // the name itself, where it is declared
	file     string    // file name as in diagnostics
	detail   string    // one-line signature, e.g. FUNCTION Tax(amount AS DECIMAL) AS DECIMAL
	export   bool
	fn       *ast.FuncDecl // for functions and subs
	goPath   string        // for Go imports: the package path
	implicit bool          // a variable first given a value by assignment, not declared
}

// funcScope is one FUNCTION or SUB and the names declared inside it.
type funcScope struct {
	decl       *symbol
	start, end int // first and last line, inclusive
	locals     []*symbol
}

// fileIndex holds the declarations of one parsed file.
type fileIndex struct {
	name    string
	path    string   // absolute path, when known
	lines   []string // the file's text, for converting positions
	file    *ast.File
	toks    []token.Token
	globals []*symbol // file level: functions, subs, consts, variables
	funcs   []*funcScope
	imports []*symbol // Go packages and Go names
	routes  []*ast.RouteStmt
	groups  []*ast.GroupStmt
	tests   []*ast.TestDecl
}

// buildIndex indexes f. toks are f's tokens, used to find where names are
// written (the tree records a statement's position, not its name's).
func buildIndex(f *ast.File, toks []token.Token) *fileIndex {
	ix := &fileIndex{name: f.Name, file: f, toks: toks}
	seen := map[string]bool{}
	addGlobal := func(s *symbol) {
		if s == nil || s.name == "" || seen[s.name] {
			return
		}
		seen[s.name] = true
		ix.globals = append(ix.globals, s)
	}

	var top []ast.Stmt
	if f.Mode == token.Classic {
		for _, l := range f.Lines {
			top = append(top, l.Stmts...)
		}
	} else {
		top = f.Body
	}

	// Functions first, so a variable can't shadow a later FUNCTION's entry.
	for _, s := range top {
		if fn, ok := s.(*ast.FuncDecl); ok && fn.Name != "" {
			sym := ix.funcSymbol(fn)
			addGlobal(sym)
			ix.funcs = append(ix.funcs, ix.funcScope(fn, sym))
		}
	}
	walk(top, func(s ast.Stmt, inFunc bool) {
		if inFunc {
			return
		}
		switch s := s.(type) {
		case *ast.ConstDecl:
			addGlobal(ix.named(s.Name, symConst, s.At, "CONST "+s.Name, s.Export))
		case *ast.DimStmt:
			addGlobal(ix.named(s.Name, symVar, s.At, dimDetail(s), false))
		case *ast.LetStmt:
			if id, ok := s.Target.(*ast.Ident); ok {
				addGlobal(&symbol{name: id.Name, written: ix.writtenAt(id.At, id.Name), kind: symVar, pos: id.At, file: f.Name, detail: id.Name, implicit: true})
			}
		case *ast.ForStmt:
			addGlobal(ix.named(s.Var, symVar, s.At, s.Var, false))
		case *ast.ForEachStmt:
			addGlobal(ix.named(s.Var, symVar, s.At, s.Var, false))
		case *ast.TryStmt:
			if s.CatchVar != "" {
				addGlobal(ix.catchVar(s))
			}
		case *ast.RouteStmt:
			ix.routes = append(ix.routes, s)
		case *ast.GroupStmt:
			ix.groups = append(ix.groups, s)
		case *ast.TestDecl:
			ix.tests = append(ix.tests, s)
		}
	})
	for _, im := range f.Imports {
		if !im.FromGo {
			continue
		}
		if im.Alias != "" {
			pos := ix.findName(im.At, im.Alias, true)
			written := ix.writtenAt(pos, im.Alias)
			ix.imports = append(ix.imports, &symbol{name: im.Alias, written: written, kind: symGoPackage,
				pos: pos, file: f.Name, goPath: im.Path,
				detail: "IMPORT " + written + ` FROM GO "` + im.Path + `"`})
		}
		for _, n := range im.Names {
			ix.imports = append(ix.imports, &symbol{name: strings.ToUpper(n), written: n, kind: symGoName,
				pos: ix.findName(im.At, n, true), file: f.Name, goPath: im.Path,
				detail: "IMPORT { " + n + ` } FROM GO "` + im.Path + `"`})
		}
	}
	return ix
}

func (ix *fileIndex) funcSymbol(fn *ast.FuncDecl) *symbol {
	kind := symFunction
	if fn.IsSub {
		kind = symSub
	}
	s := ix.named(fn.Name, kind, fn.At, funcDetail(fn), fn.Export)
	s.fn = fn
	return s
}

func (ix *fileIndex) funcScope(fn *ast.FuncDecl, sym *symbol) *funcScope {
	sc := &funcScope{decl: sym, start: fn.At.Line, end: ix.endLine(fn)}
	seen := map[string]bool{}
	add := func(s *symbol) {
		if s == nil || s.name == "" || seen[s.name] {
			return
		}
		seen[s.name] = true
		sc.locals = append(sc.locals, s)
	}
	for _, p := range fn.Params {
		d := p.Name
		if p.Type.Name != "" {
			d += " AS " + p.Type.Name
		}
		add(ix.named(p.Name, symParam, fn.At, "(parameter) "+d, false))
	}
	walk(fn.Body, func(s ast.Stmt, _ bool) {
		switch s := s.(type) {
		case *ast.DimStmt:
			add(ix.named(s.Name, symVar, s.At, dimDetail(s), false))
		case *ast.ConstDecl:
			add(ix.named(s.Name, symConst, s.At, "CONST "+s.Name, false))
		case *ast.ForStmt:
			add(ix.named(s.Var, symVar, s.At, s.Var, false))
		case *ast.ForEachStmt:
			add(ix.named(s.Var, symVar, s.At, s.Var, false))
		case *ast.TryStmt:
			if s.CatchVar != "" {
				add(ix.catchVar(s))
			}
		case *ast.LetStmt:
			if id, ok := s.Target.(*ast.Ident); ok {
				add(&symbol{name: id.Name, written: ix.writtenAt(id.At, id.Name), kind: symVar, pos: id.At, file: ix.name, detail: id.Name, implicit: true})
			}
		}
	})
	return sc
}

// endLine is the line of a FUNCTION's END FUNCTION (or END SUB), or, if it
// is missing, the line before the next top-level declaration.
func (ix *fileIndex) endLine(fn *ast.FuncDecl) int {
	closer := token.FUNCTION
	if fn.IsSub {
		closer = token.SUB
	}
	for i, t := range ix.toks {
		if t.Pos.Line <= fn.At.Line || t.Kind != token.END || i+1 >= len(ix.toks) {
			continue
		}
		if ix.toks[i+1].Kind == closer {
			return t.Pos.Line
		}
	}
	last := 1
	if n := len(ix.toks); n > 0 {
		last = ix.toks[n-1].Pos.Line
	}
	return last
}

// named makes a symbol for a name declared by the statement at at.
func (ix *fileIndex) named(name string, kind symKind, at token.Pos, detail string, export bool) *symbol {
	if name == "" {
		return nil
	}
	pos := ix.findName(at, name, true)
	return &symbol{name: name, written: ix.writtenAt(pos, name), kind: kind, pos: pos, file: ix.name, detail: detail, export: export}
}

func (ix *fileIndex) catchVar(s *ast.TryStmt) *symbol {
	pos := s.At
	for i, t := range ix.toks {
		if posBefore(t.Pos, s.At) || t.Kind != token.CATCH || i+1 >= len(ix.toks) {
			continue
		}
		if n := ix.toks[i+1]; n.Kind == token.Ident && strings.EqualFold(n.Text, s.CatchVar) {
			pos = n.Pos
			break
		}
	}
	return &symbol{name: s.CatchVar, written: ix.writtenAt(pos, s.CatchVar), kind: symVar, pos: pos, file: ix.name, detail: "CATCH " + s.CatchVar}
}

// findName finds where name is written at or after from: on the same line,
// or anywhere later when sameLine is false. It falls back to from.
func (ix *fileIndex) findName(from token.Pos, name string, sameLine bool) token.Pos {
	for _, t := range ix.toks {
		if posBefore(t.Pos, from) {
			continue
		}
		if sameLine && t.Pos.Line != from.Line {
			break
		}
		if t.Kind == token.Ident && strings.EqualFold(t.Text, name) {
			return t.Pos
		}
	}
	return from
}

// writtenAt is the spelling of the identifier token at pos, or name.
func (ix *fileIndex) writtenAt(pos token.Pos, name string) string {
	for _, t := range ix.toks {
		if t.Pos.Line == pos.Line && t.Pos.Col == pos.Col && t.Kind == token.Ident {
			return t.Text
		}
	}
	return name
}

// scopeAt returns the FUNCTION or SUB containing line, if any.
func (ix *fileIndex) scopeAt(line int) *funcScope {
	for _, sc := range ix.funcs {
		if line >= sc.start && line <= sc.end {
			return sc
		}
	}
	return nil
}

// lookup resolves name as seen from line: parameters and locals declared
// with DIM, CONST, FOR or CATCH first, then file-level names, then names
// first assigned inside the function.
func (ix *fileIndex) lookup(name string, line int) *symbol {
	sc := ix.scopeAt(line)
	if sc != nil {
		for _, s := range sc.locals {
			if s.name == name && !s.implicit {
				return s
			}
		}
	}
	for _, s := range ix.globals {
		if s.name == name {
			return s
		}
	}
	for _, s := range ix.imports {
		if s.name == name {
			return s
		}
	}
	if sc != nil {
		for _, s := range sc.locals {
			if s.name == name {
				return s
			}
		}
	}
	return nil
}

// exported returns the file's exported FUNCTION, SUB and CONST declarations.
func (ix *fileIndex) exported() []*symbol {
	var out []*symbol
	for _, s := range ix.globals {
		if s.export {
			out = append(out, s)
		}
	}
	return out
}

func posBefore(a, b token.Pos) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

func funcDetail(fn *ast.FuncDecl) string {
	var b strings.Builder
	if fn.Export {
		b.WriteString("EXPORT ")
	}
	if fn.IsSub {
		b.WriteString("SUB ")
	} else {
		b.WriteString("FUNCTION ")
	}
	b.WriteString(fn.Name)
	b.WriteString("(")
	for i, p := range fn.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(p.Name)
		if p.Type.Name != "" {
			b.WriteString(" AS " + p.Type.Name)
		}
		if p.Default != nil {
			b.WriteString(" = …")
		}
	}
	b.WriteString(")")
	if fn.Result.Name != "" {
		b.WriteString(" AS " + fn.Result.Name)
	}
	return b.String()
}

func dimDetail(s *ast.DimStmt) string {
	d := "DIM " + s.Name
	if s.Shared {
		d = "SHARED " + d
	}
	t := s.Type.Name
	if t == "" {
		t = "ANY"
	}
	return d + " AS " + t
}

// walk calls fn for every statement in stmts and the blocks inside them.
// inFunc is true inside a FUNCTION or SUB body.
func walk(stmts []ast.Stmt, fn func(s ast.Stmt, inFunc bool)) {
	var visit func([]ast.Stmt, bool)
	visit = func(list []ast.Stmt, inFunc bool) {
		for _, s := range list {
			if s == nil {
				continue
			}
			fn(s, inFunc)
			switch s := s.(type) {
			case *ast.FuncDecl:
				visit(s.Body, true)
			case *ast.IfStmt:
				visit(s.Then, inFunc)
				visit(s.Else, inFunc)
			case *ast.ForStmt:
				visit(s.Body, inFunc)
			case *ast.ForEachStmt:
				visit(s.Body, inFunc)
			case *ast.WhileStmt:
				visit(s.Body, inFunc)
			case *ast.DoStmt:
				visit(s.Body, inFunc)
			case *ast.SelectStmt:
				for _, c := range s.Cases {
					visit(c.Body, inFunc)
				}
				visit(s.Else, inFunc)
			case *ast.TryStmt:
				visit(s.Body, inFunc)
				visit(s.Catch, inFunc)
				visit(s.Finally, inFunc)
			case *ast.TransactionStmt:
				visit(s.Body, inFunc)
			case *ast.ParallelStmt:
				visit(s.Body, inFunc)
			case *ast.TestDecl:
				visit(s.Body, inFunc)
			case *ast.GroupStmt:
				for _, r := range s.Routes {
					fn(r, inFunc)
				}
			}
		}
	}
	visit(stmts, false)
}
