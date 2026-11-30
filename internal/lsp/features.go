package lsp

import (
	"fmt"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// ---- finding what is under the cursor ----

// tokenAt returns the index of the token under p, or of the word that ends
// exactly at p (the cursor right after a name), or -1.
func tokenAt(d *document, p Position) int {
	at := fromPosition(d.lines, "", p)
	end := -1
	for i, t := range d.toks {
		if t.Pos.Line != at.Line || t.Kind == token.Newline || t.Kind == token.EOF {
			continue
		}
		w := utf8.RuneCountInString(tokenSource(t))
		if at.Col >= t.Pos.Col && at.Col < t.Pos.Col+w {
			return i
		}
		if at.Col == t.Pos.Col+w && (t.Kind == token.Ident || t.Kind.IsKeyword()) {
			end = i
		}
	}
	return end
}

// target is what a name under the cursor refers to.
type target struct {
	sym     *symbol     // a declaration in the program
	ix      *fileIndex  // the file sym is declared in
	builtin *refBuiltin // a built-in function
	keyword *refKeyword
	typ     *refType
	goObj   types.Object // a member of an imported Go package
	goPath  string
	reqDoc  string // a member of req
	reqName string
}

// resolve works out what the token at i refers to.
func (s *Server) resolve(d *document, i int) *target {
	if i < 0 || i >= len(d.toks) {
		return nil
	}
	t := d.toks[i]
	line := t.Pos.Line
	name := strings.ToUpper(t.Text)

	// x.member
	if i >= 2 && d.toks[i-1].Kind == token.Dot && (t.Kind == token.Ident || t.Kind.IsKeyword()) {
		x := d.toks[i-2]
		if x.Kind != token.Ident {
			return nil
		}
		xs := d.index.lookup(strings.ToUpper(x.Text), line)
		if xs != nil && xs.kind == symGoPackage {
			if obj := goMember(xs.goPath, t.Text); obj != nil {
				return &target{goObj: obj, goPath: xs.goPath}
			}
			return nil
		}
		if strings.EqualFold(x.Text, "req") {
			for _, m := range requestMembers {
				if m.name == t.Text {
					return &target{reqDoc: m.doc, reqName: m.name}
				}
			}
		}
		return nil
	}

	if t.Kind.IsKeyword() {
		if t.Kind == token.NIL && i > 0 && d.toks[i-1].Kind == token.AS {
			return &target{typ: s.ref.typ["NIL"]}
		}
		if k := s.ref.keyword[name]; k != nil {
			return &target{keyword: k}
		}
		return nil
	}
	if t.Kind != token.Ident {
		return nil
	}
	if i > 0 && d.toks[i-1].Kind == token.AS {
		if ty := s.ref.typ[name]; ty != nil {
			return &target{typ: ty}
		}
	}
	if sym := d.index.lookup(name, line); sym != nil {
		return &target{sym: sym, ix: d.index}
	}
	if sym, ix := s.imported(d, name); sym != nil {
		return &target{sym: sym, ix: ix}
	}
	if b := s.ref.builtin[name]; b != nil {
		return &target{builtin: b}
	}
	return nil
}

// imported finds name among the declarations exported by the .bas files d
// imports, using the last finished check.
func (s *Server) imported(d *document, name string) (*symbol, *fileIndex) {
	for _, im := range d.index.file.Imports {
		if im.FromGo {
			continue
		}
		if im.Names != nil && !containsFold(im.Names, name) {
			continue
		}
		ix := s.importedFile(d, im)
		if ix == nil {
			continue
		}
		for _, sym := range ix.exported() {
			if sym.name == name {
				return sym, ix
			}
		}
	}
	return nil, nil
}

// importedFile is the index of the file an IMPORT names, if the last check
// loaded it.
func (s *Server) importedFile(d *document, im *ast.Import) *fileIndex {
	s.mu.Lock()
	others := d.others
	s.mu.Unlock()
	if d.path == "" || others == nil {
		return nil
	}
	want := filepath.Join(filepath.Dir(d.path), filepath.FromSlash(strings.ReplaceAll(im.Path, `\`, "/")))
	for abs, ix := range others {
		if samePath(abs, want) {
			return ix
		}
	}
	return nil
}

func containsFold(list []string, name string) bool {
	for _, n := range list {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// ---- hover ----

func (s *Server) hover(d *document, p Position) *Hover {
	i := tokenAt(d, p)
	tg := s.resolve(d, i)
	if tg == nil {
		return nil
	}
	var b strings.Builder
	switch {
	case tg.sym != nil:
		fmt.Fprintf(&b, "```basic\n%s\n```", tg.sym.detail)
		switch tg.sym.kind {
		case symGoPackage:
			fmt.Fprintf(&b, "\n\nGo package `%s`", tg.sym.goPath)
		case symGoName:
			if obj := goMember(tg.sym.goPath, tg.sym.written); obj != nil {
				fmt.Fprintf(&b, "\n\n```go\n%s\n```", goString(obj))
			}
		}
		if tg.ix != d.index {
			fmt.Fprintf(&b, "\n\nDeclared in `%s:%d`", tg.sym.file, tg.sym.pos.Line)
		}
	case tg.builtin != nil:
		fmt.Fprintf(&b, "```basic\n%s\n```\n\n%s", tg.builtin.signature(), tg.builtin.Doc)
		if tg.builtin.Mode == "classic" {
			b.WriteString("\n\n*Classic mode only.*")
		}
	case tg.keyword != nil:
		if tg.keyword.Syntax != "" {
			fmt.Fprintf(&b, "```basic\n%s\n```\n\n", tg.keyword.Syntax)
		}
		b.WriteString(tg.keyword.Doc)
	case tg.typ != nil:
		fmt.Fprintf(&b, "```basic\nAS %s\n```\n\n%s", tg.typ.Name, tg.typ.Doc)
	case tg.goObj != nil:
		fmt.Fprintf(&b, "```go\n%s\n```\n\nFrom Go package `%s`", goString(tg.goObj), tg.goPath)
	case tg.reqDoc != "":
		fmt.Fprintf(&b, "```basic\nreq.%s\n```\n\n%s", tg.reqName, tg.reqDoc)
	default:
		return nil
	}
	r := tokenRange(d.lines, d.toks[i])
	return &Hover{Contents: MarkupContent{Kind: "markdown", Value: b.String()}, Range: &r}
}

// ---- go to definition ----

func (s *Server) definition(d *document, p Position) *Location {
	tg := s.resolve(d, tokenAt(d, p))
	if tg == nil || tg.sym == nil {
		return nil
	}
	if tg.ix == d.index {
		return &Location{URI: d.uri, Range: nameRange(d.lines, tg.sym)}
	}
	if tg.ix.path == "" {
		return nil
	}
	return &Location{URI: pathToURI(tg.ix.path), Range: nameRange(tg.ix.lines, tg.sym)}
}

// nameRange is the range of a symbol's name where it is declared.
func nameRange(lines []string, sym *symbol) Range {
	start := toPosition(lines, sym.pos)
	end := toPosition(lines, token.Pos{Line: sym.pos.Line, Col: sym.pos.Col + utf8.RuneCountInString(sym.written)})
	return Range{Start: start, End: end}
}

// ---- document symbols ----

func (s *Server) symbols(d *document) []DocumentSymbol {
	ix := d.index
	out := []DocumentSymbol{}
	for _, sc := range ix.funcs {
		kind := SymbolFunction
		if sc.decl.kind == symSub {
			kind = SymbolMethod
		}
		sel := nameRange(d.lines, sc.decl)
		out = append(out, DocumentSymbol{
			Name: sc.decl.written, Detail: sc.decl.detail, Kind: kind,
			Range:          Range{Start: Position{Line: sc.start - 1}, End: lineRange(d.lines, sc.end-1).End},
			SelectionRange: sel,
		})
	}
	for _, g := range ix.globals {
		if g.kind == symFunction || g.kind == symSub {
			continue
		}
		kind := SymbolVariable
		if g.kind == symConst {
			kind = SymbolConstant
		}
		r := nameRange(d.lines, g)
		out = append(out, DocumentSymbol{Name: g.written, Detail: g.detail, Kind: kind, Range: r, SelectionRange: r})
	}
	for _, im := range ix.imports {
		r := nameRange(d.lines, im)
		out = append(out, DocumentSymbol{Name: im.written, Detail: im.goPath, Kind: SymbolModule, Range: r, SelectionRange: r})
	}
	grouped := map[*ast.RouteStmt]bool{}
	for _, g := range ix.groups {
		gs := DocumentSymbol{Name: "ROUTE GROUP " + g.Prefix, Kind: SymbolModule,
			Range: lineRange(d.lines, g.At.Line-1), SelectionRange: lineRange(d.lines, g.At.Line-1)}
		for _, r := range g.Routes {
			grouped[r] = true
			gs.Children = append(gs.Children, routeSymbol(d, r, g.Prefix))
		}
		if n := len(gs.Children); n > 0 {
			gs.Range.End = gs.Children[n-1].Range.End
		}
		out = append(out, gs)
	}
	for _, r := range ix.routes {
		if !grouped[r] {
			out = append(out, routeSymbol(d, r, ""))
		}
	}
	for _, t := range ix.tests {
		r := lineRange(d.lines, t.At.Line-1)
		out = append(out, DocumentSymbol{Name: `TEST "` + t.Name + `"`, Kind: SymbolMethod, Range: r, SelectionRange: r})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].SelectionRange.Start, out[j].SelectionRange.Start
		return a.Line < b.Line || a.Line == b.Line && a.Character < b.Character
	})
	return out
}

func routeSymbol(d *document, r *ast.RouteStmt, prefix string) DocumentSymbol {
	detail := "CALL " + r.Handler
	if r.Handler == "" {
		detail = fmt.Sprintf("GOSUB %d", r.GosubLine)
	}
	rg := lineRange(d.lines, r.At.Line-1)
	return DocumentSymbol{Name: r.Method + " " + prefix + r.Path, Detail: detail, Kind: SymbolEvent, Range: rg, SelectionRange: rg}
}

// ---- completion ----

func (s *Server) completion(d *document, p Position) *CompletionList {
	at := fromPosition(d.lines, "", p)
	// The tokens on this line before the cursor, minus the word being typed.
	var before []token.Token
	for _, t := range d.toks {
		if t.Pos.Line != at.Line || t.Kind == token.Newline || t.Kind == token.EOF || t.Pos.Col >= at.Col {
			continue
		}
		before = append(before, t)
	}
	if n := len(before); n > 0 {
		last := before[n-1]
		w := utf8.RuneCountInString(tokenSource(last))
		if last.Pos.Col+w == at.Col && (last.Kind == token.Ident || last.Kind.IsKeyword()) {
			before = before[:n-1]
		}
	}
	var prev token.Token
	if n := len(before); n > 0 {
		prev = before[n-1]
	}

	list := &CompletionList{Items: []CompletionItem{}}
	switch {
	case prev.Kind == token.Dot:
		list.Items = s.memberItems(d, before, at.Line)
	case prev.Kind == token.AS:
		for _, t := range s.ref.Types {
			list.Items = append(list.Items, CompletionItem{Label: t.Name, Kind: CompletionTypeParm, Documentation: markdown(t.Doc)})
		}
	case prev.Kind == token.ROUTE:
		for _, m := range s.ref.HTTPMethods {
			list.Items = append(list.Items, CompletionItem{Label: m, Kind: CompletionKeyword})
		}
		list.Items = append(list.Items, CompletionItem{Label: "GROUP", Kind: CompletionKeyword})
	case prev.Kind == token.LOG:
		for _, l := range s.ref.LogLevels {
			list.Items = append(list.Items, CompletionItem{Label: `"` + l + `"`, Kind: CompletionConstant})
		}
	default:
		if atStatementStart(before) {
			list.Items = append(list.Items, s.keywordItems(d)...)
		}
		list.Items = append(list.Items, s.valueItems(d, at.Line)...)
	}
	return list
}

// atStatementStart reports whether the cursor is where a statement begins.
func atStatementStart(before []token.Token) bool {
	if len(before) == 0 {
		return true
	}
	switch before[len(before)-1].Kind {
	case token.LineNumber, token.Colon, token.THEN, token.ELSE:
		return true
	}
	return false
}

func (s *Server) keywordItems(d *document) []CompletionItem {
	var out []CompletionItem
	for _, k := range s.ref.Keywords {
		if k.Mode == "classic" && d.mode != token.Classic {
			continue
		}
		it := CompletionItem{Label: k.Name, Kind: CompletionKeyword, Detail: k.Syntax, Documentation: markdown(k.Doc), SortText: "2" + k.Name}
		if k.Snippet != "" {
			it.Kind, it.InsertText, it.InsertTextFormat = CompletionSnippet, k.Snippet, InsertSnippet
		}
		out = append(out, it)
	}
	return out
}

// valueItems are the names usable in an expression at line.
func (s *Server) valueItems(d *document, line int) []CompletionItem {
	var out []CompletionItem
	seen := map[string]bool{}
	addSym := func(sym *symbol, from string) {
		if sym == nil || seen[sym.name] {
			return
		}
		seen[sym.name] = true
		it := CompletionItem{Label: sym.written, Detail: sym.detail, SortText: "0" + sym.name}
		switch sym.kind {
		case symFunction, symSub:
			it.Kind = CompletionFunction
			it.InsertText, it.InsertTextFormat = callSnippet(sym.written, len(sym.fn.Params)), InsertSnippet
		case symConst:
			it.Kind = CompletionConstant
		case symGoPackage:
			it.Kind = CompletionModule
		case symGoName:
			it.Kind = CompletionFunction
		default:
			it.Kind = CompletionVariable
		}
		if from != "" {
			it.Documentation = markdown("From `" + from + "`")
		}
		out = append(out, it)
	}
	if sc := d.index.scopeAt(line); sc != nil {
		for _, l := range sc.locals {
			addSym(l, "")
		}
	}
	for _, g := range d.index.globals {
		addSym(g, "")
	}
	for _, im := range d.index.imports {
		addSym(im, "")
	}
	for _, im := range d.index.file.Imports {
		if im.FromGo {
			continue
		}
		if ix := s.importedFile(d, im); ix != nil {
			for _, sym := range ix.exported() {
				if im.Names == nil || containsFold(im.Names, sym.name) {
					addSym(sym, sym.file)
				}
			}
		}
	}
	for i := range s.ref.Builtins {
		b := &s.ref.Builtins[i]
		if seen[b.Name] || b.Mode == "classic" && d.mode != token.Classic {
			continue
		}
		out = append(out, CompletionItem{
			Label: b.Name, Kind: CompletionFunction, Detail: b.signature(), Documentation: markdown(b.Doc),
			InsertText: callSnippet(b.Name, len(b.Params)), InsertTextFormat: InsertSnippet, SortText: "1" + b.Name,
		})
	}
	for _, k := range []string{"TRUE", "FALSE", "NIL", "AND", "OR", "NOT", "MOD"} {
		it := CompletionItem{Label: k, Kind: CompletionKeyword, SortText: "3" + k}
		if r := s.ref.keyword[k]; r != nil {
			it.Documentation = markdown(r.Doc)
		}
		out = append(out, it)
	}
	return out
}

// callSnippet inserts NAME() or NAME(…) with the cursor between the parens.
func callSnippet(name string, params int) string {
	if params == 0 {
		return name + "()"
	}
	return name + "($0)"
}

// memberItems completes x. for a Go package alias or req.
func (s *Server) memberItems(d *document, before []token.Token, line int) []CompletionItem {
	n := len(before)
	if n < 2 || before[n-2].Kind != token.Ident {
		return []CompletionItem{}
	}
	x := before[n-2]
	out := []CompletionItem{}
	if sym := d.index.lookup(strings.ToUpper(x.Text), line); sym != nil && sym.kind == symGoPackage {
		for _, obj := range goMembers(sym.goPath) {
			it := CompletionItem{Label: obj.Name(), Kind: goCompletionKind(obj), Detail: goString(obj)}
			if _, ok := obj.(*types.Func); ok {
				it.InsertText, it.InsertTextFormat = obj.Name()+"($0)", InsertSnippet
			}
			out = append(out, it)
		}
		return out
	}
	if strings.EqualFold(x.Text, "req") {
		for _, m := range requestMembers {
			out = append(out, CompletionItem{Label: m.name, Kind: CompletionField, Documentation: markdown(m.doc)})
		}
	}
	return out
}

// ---- signature help ----

func (s *Server) signatureHelp(d *document, p Position) *SignatureHelp {
	at := fromPosition(d.lines, "", p)
	// Walk back from the cursor to the "(" of the call it is inside.
	last := -1
	for i, t := range d.toks {
		if t.Pos.Line < at.Line || t.Pos.Line == at.Line && t.Pos.Col < at.Col {
			last = i
		}
	}
	depth, commas, open := 0, 0, -1
	for i := last; i >= 0; i-- {
		t := d.toks[i]
		switch t.Kind {
		case token.RParen, token.RBrack, token.RBrace:
			depth++
		case token.LBrack, token.LBrace:
			depth--
		case token.LParen:
			if depth == 0 {
				open = i
			} else {
				depth--
			}
		case token.Comma:
			if depth == 0 {
				commas++
			}
		case token.Newline:
			if depth == 0 && (i == 0 || !continuesLine(d.toks[i-1].Kind)) {
				return nil
			}
		}
		if open >= 0 || depth < 0 {
			break
		}
	}
	if open < 1 {
		return nil
	}
	sig := s.signatureOf(d, open-1)
	if sig == nil {
		return nil
	}
	active := commas
	if n := len(sig.Parameters); n > 0 && active >= n {
		active = n - 1
	}
	return &SignatureHelp{Signatures: []SignatureInformation{*sig}, ActiveParameter: active}
}

// signatureOf describes the function named by the token at i.
func (s *Server) signatureOf(d *document, i int) *SignatureInformation {
	tg := s.resolve(d, i)
	if tg == nil {
		return nil
	}
	switch {
	case tg.sym != nil && tg.sym.fn != nil:
		var params []string
		for _, p := range tg.sym.fn.Params {
			l := p.Name
			if p.Type.Name != "" {
				l += " AS " + p.Type.Name
			}
			params = append(params, l)
		}
		return sigInfo(tg.sym.written, params, "", tg.sym.detail)
	case tg.builtin != nil:
		return sigInfo(tg.builtin.Name, tg.builtin.Params, tg.builtin.Returns, tg.builtin.Doc)
	case tg.goObj != nil:
		fn, ok := tg.goObj.(*types.Func)
		if !ok {
			return nil
		}
		sig := fn.Type().(*types.Signature)
		var params []string
		q := types.RelativeTo(fn.Pkg())
		for i := 0; i < sig.Params().Len(); i++ {
			v := sig.Params().At(i)
			if i == 0 && strings.HasSuffix(v.Type().String(), "context.Context") {
				continue // RIP passes the request context itself
			}
			params = append(params, v.Name()+" "+types.TypeString(v.Type(), q))
		}
		return sigInfo(fn.Name(), params, "", goString(fn))
	}
	return nil
}

func sigInfo(name string, params []string, returns, doc string) *SignatureInformation {
	label := name + "(" + strings.Join(params, ", ") + ")"
	if returns != "" {
		label += " → " + returns
	}
	si := &SignatureInformation{Label: label, Parameters: []ParameterInformation{}}
	for _, p := range params {
		si.Parameters = append(si.Parameters, ParameterInformation{Label: p})
	}
	if doc != "" {
		si.Documentation = markdown(doc)
	}
	return si
}
