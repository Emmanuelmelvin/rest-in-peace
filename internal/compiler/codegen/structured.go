package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// Scoping rules (structured mode):
//   - Every name assigned in top-level code (LET, DIM, CONST, FOR and FOR EACH
//     variables, at any block depth) is a module-level variable: a Go package var.
//   - Inside a FUNCTION or SUB, every name the function assigns (parameters,
//     LET, DIM, CONST, FOR and FOR EACH variables) is local, even when a
//     module-level variable has the same name, as in QBasic
//     (testdata/golden/structured/function_locals.bas). A name the function
//     only reads is the module-level variable or CONST. Module-level maps
//     and arrays can still be changed through x.name = … and x[i] = ….
//   - Locals live for the whole function, as in BASIC, so they are declared
//     at the top of the Go function.

func (g *gen) structuredFile(o *out) {
	g.collectFuncs()
	top := &scope{}
	g.collectDecls(g.file.Body, top, g.addGlobal)
	g.bindBasImports()
	for _, fn := range g.funcOrder {
		g.collectLocals(fn)
	}

	g.emitGlobals(o)
	for _, fn := range g.funcOrder {
		g.emitFunc(o, fn)
	}
	o.w("func ", g.runName(), "(c *rt.Ctx) {")
	o.w("defer c.Enter()()")
	g.block(o, g.file.Body, top)
	o.w("}")
}

// ---- Collecting names ----

func (g *gen) collectFuncs() {
	for _, s := range g.file.Body {
		d, ok := s.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := canon(d.Name)
		if prev := g.funcs[name]; prev != nil {
			g.errorf(d.At, diag.Syntax, "%s is already defined at line %d", d.Name, prev.decl.At.Line)
			continue
		}
		fn := &fnInfo{decl: d, name: name, goName: g.mangle(name), isSub: d.IsSub, locals: map[string]*varInfo{}}
		if !d.IsSub {
			fn.result, fn.resultDecl = g.typeRef(d.At, d.Result)
		}
		for _, p := range d.Params {
			pn := canon(p.Name)
			if _, dup := fn.locals[pn]; dup {
				g.errorf(d.At, diag.Syntax, "%s has two parameters named %s", d.Name, p.Name)
				continue
			}
			t, decl := g.typeRef(d.At, p.Type)
			v := &varInfo{name: pn, goName: g.mangle(pn), t: t, decl: decl, param: true}
			fn.params = append(fn.params, v)
			fn.locals[pn] = v
		}
		g.funcs[name] = fn
		g.funcOrder = append(g.funcOrder, fn)
	}
	for _, fn := range g.funcOrder {
		for _, p := range fn.params {
			if g.funcs[p.name] != nil {
				g.errorf(fn.decl.At, diag.Syntax, "parameter %s has the same name as a FUNCTION; rename one of them", p.name)
			}
		}
	}
}

// declKind says how a name was introduced.
type declKind int

const (
	declLet declKind = iota
	declDim
	declConst
	declLoop
)

// collectDecls walks stmts (not into FUNCTION bodies) and reports every name
// they introduce, in source order.
func (g *gen) collectDecls(stmts []ast.Stmt, sc *scope, add func(kind declKind, name string, p token.Pos, s ast.Stmt, sc *scope)) {
	for _, s := range stmts {
		switch s := s.(type) {
		case *ast.LetStmt:
			if id, ok := s.Target.(*ast.Ident); ok {
				add(declLet, canon(id.Name), s.At, s, sc)
			}
		case *ast.DimStmt:
			add(declDim, canon(s.Name), s.At, s, sc)
		case *ast.ConstDecl:
			add(declConst, canon(s.Name), s.At, s, sc)
		case *ast.ForStmt:
			add(declLoop, canon(s.Var), s.At, s, sc)
			g.collectDecls(s.Body, sc, add)
		case *ast.ForEachStmt:
			add(declLoop, canon(s.Var), s.At, s, sc)
			g.collectDecls(s.Body, sc, add)
		case *ast.IfStmt:
			g.collectDecls(s.Then, sc, add)
			g.collectDecls(s.Else, sc, add)
		case *ast.WhileStmt:
			g.collectDecls(s.Body, sc, add)
		case *ast.DoStmt:
			g.collectDecls(s.Body, sc, add)
		case *ast.SelectStmt:
			for _, c := range s.Cases {
				g.collectDecls(c.Body, sc, add)
			}
			g.collectDecls(s.Else, sc, add)
		case *ast.TryStmt:
			g.collectTry(s, sc, add) // try.go
		case *ast.TransactionStmt:
			g.collectDecls(s.Body, sc, add)
		case *ast.ParallelStmt:
			g.collectDecls(s.Body, sc, add)
		}
	}
}

// addGlobal records a module-level name.
func (g *gen) addGlobal(kind declKind, name string, p token.Pos, s ast.Stmt, sc *scope) {
	if g.funcs[name] != nil {
		g.errorf(p, diag.Syntax, "%s is already a FUNCTION or SUB; pick another name for the variable", name)
		return
	}
	v := g.globals[name]
	if v == nil {
		v = &varInfo{name: name, goName: g.mangle(name)}
	} else if v.konst || kind == declConst {
		g.errorf(p, diag.Syntax, "%s is a CONST, so it cannot be declared or assigned again", name)
		return
	}
	g.declare(v, kind, s, sc)
	if g.globals[name] == nil {
		g.globals[name] = v
		g.globOrder = append(g.globOrder, v)
	}
}

// declare applies a DIM or CONST to v.
func (g *gen) declare(v *varInfo, kind declKind, s ast.Stmt, sc *scope) {
	switch kind {
	case declDim:
		d := s.(*ast.DimStmt)
		t, decl := g.typeRef(d.At, d.Type)
		if v.decl != "" && (v.decl != decl || v.t != t) {
			g.errorf(d.At, diag.TypeMismatch, "%s was already declared AS %s", d.Name, v.decl)
			return
		}
		v.t, v.decl = t, decl
		if decl == "" {
			v.decl = "ANY"
		}
		g.markSharedDecl(d, v)
	case declConst:
		c := s.(*ast.ConstDecl)
		v.konst = true
		if e, ok := g.trial(func() gexpr { return g.expr(c.Value, sc) }); ok && e.konst && e.t != tAny {
			v.t, v.goConst = e.t, e.code
		}
	}
}

// collectLocals finds the locals of a FUNCTION or SUB.
func (g *gen) collectLocals(fn *fnInfo) {
	sc := &scope{fn: fn}
	add := func(v *varInfo) {
		fn.locals[v.name] = v
		fn.localOrder = append(fn.localOrder, v)
	}
	conflict := func(name string, p token.Pos) bool {
		if g.funcs[name] != nil {
			g.errorf(p, diag.Syntax, "%s is already a FUNCTION or SUB; pick another name for the variable", name)
			return true
		}
		return false
	}
	// DIM, CONST and loop variables first, so a LET before a DIM still sees the local.
	g.collectDecls(fn.decl.Body, sc, func(kind declKind, name string, p token.Pos, s ast.Stmt, sc *scope) {
		if kind == declLet || conflict(name, p) {
			return
		}
		v := fn.locals[name]
		if v != nil && v.param && kind != declLoop {
			g.errorf(p, diag.Syntax, "%s is already a parameter of %s", name, fn.decl.Name)
			return
		}
		if v != nil && v.konst {
			g.errorf(p, diag.Syntax, "%s is a CONST, so it cannot be declared or assigned again", name)
			return
		}
		if v == nil {
			v = &varInfo{name: name, goName: g.mangle(name)}
			add(v)
		} else if kind == declConst {
			g.errorf(p, diag.Syntax, "%s is already a variable, so it cannot become a CONST", name)
			return
		}
		g.declare(v, kind, s, sc)
	})
	g.collectDecls(fn.decl.Body, sc, func(kind declKind, name string, p token.Pos, s ast.Stmt, sc *scope) {
		if kind != declLet || fn.locals[name] != nil || conflict(name, p) {
			return
		}
		if gv := g.globals[name]; gv != nil && (gv.konst || g.isSharedVar(gv)) {
			return // assigning a module-level CONST is reported where it happens; SHARED stays global
		}
		add(&varInfo{name: name, goName: g.mangle(name)})
	})
}

// ---- Emitting declarations ----

func (g *gen) emitGlobals(o *out) {
	var consts, vars []*varInfo
	for _, v := range g.globOrder {
		if v.goConst != "" {
			consts = append(consts, v)
		} else {
			vars = append(vars, v)
		}
	}
	if len(consts) > 0 {
		o.w("const (")
		for _, v := range consts {
			o.w(v.goName, " ", v.t.goType(), " = ", v.goConst)
		}
		o.w(")")
		o.w("")
	}
	if len(vars) > 0 {
		o.w("var (")
		for _, v := range vars {
			o.w(v.goName, " ", g.globalGoType(v))
		}
		o.w(")")
		o.w("")
	}
}

func (g *gen) emitFunc(o *out, fn *fnInfo) {
	d := fn.decl
	sig := []string{"c *rt.Ctx"}
	for _, p := range fn.params {
		sig = append(sig, p.goName+" "+p.t.goType())
	}
	result := ""
	if !fn.isSub {
		result = " " + fn.result.goType()
	}
	g.dir(o, d.At)
	o.w("func ", fn.goName, "(", strings.Join(sig, ", "), ")", result, " {")
	g.dir(o, d.At)
	o.w("defer c.Enter()()")
	for _, v := range fn.localOrder {
		if v.goConst != "" {
			o.w("const ", v.goName, " ", v.t.goType(), " = ", v.goConst)
		} else {
			o.w("var ", v.goName, " ", v.t.goType())
			o.w("_ = ", v.goName)
		}
	}
	g.block(o, d.Body, &scope{fn: fn})
	if !fn.isSub {
		o.w("return ", zeroForDecl(fn.result, fn.resultDecl))
	}
	o.w("}")
	o.w("")
}

// ---- Statements ----

func (g *gen) block(o *out, stmts []ast.Stmt, sc *scope) {
	for _, s := range stmts {
		g.stmt(o, s, sc)
	}
}

// nested compiles a block one level deeper.
func (g *gen) nested(o *out, stmts []ast.Stmt, sc *scope) {
	sc.depth++
	g.block(o, stmts, sc)
	sc.depth--
}

func (g *gen) stmt(o *out, s ast.Stmt, sc *scope) {
	if d, ok := s.(*ast.FuncDecl); ok {
		if sc.fn != nil || sc.depth > 0 {
			g.errorf(d.At, diag.Syntax, "FUNCTION and SUB go at the top level of the file, not inside another block")
		}
		return // hoisted to package level
	}
	if g.simpleStmt(o, s, sc) || g.laterStmt(o, s, sc) {
		return
	}
	g.dir(o, s.Pos())
	switch s := s.(type) {
	case *ast.IfStmt:
		o.w("if ", truthy(g.expr(s.Cond, sc)), " {")
		g.nested(o, s.Then, sc)
		if len(s.Else) > 0 {
			o.w("} else {")
			g.nested(o, s.Else, sc)
		}
		o.w("}")

	case *ast.ForStmt:
		g.forStmt(o, s, sc)

	case *ast.ForEachStmt:
		v := g.loopVar(s.Var, s.At, sc, false)
		id := g.next()
		x := g.expr(s.In, sc)
		lp := &loop{kind: token.FOR, label: "rip_loop" + id}
		var body out
		body.w("for _, rip_it", id, " := range rt.Iter(", x.code, ") {")
		g.guard(&body)
		g.dir(&body, s.At)
		body.w(v.goName, " = ", coerceDecl(gexpr{"rip_it" + id, tAny, false}, v.t, v.decl))
		g.loopBody(&body, s.Body, sc, lp)
		body.w("}")
		g.emitLabeled(o, s.At, lp, &body)

	case *ast.WhileStmt:
		lp := &loop{kind: token.WHILE, label: "rip_loop" + g.next()}
		var body out
		body.w("for ", truthy(g.expr(s.Cond, sc)), " {")
		g.guard(&body)
		g.loopBody(&body, s.Body, sc, lp)
		body.w("}")
		g.emitLabeled(o, s.At, lp, &body)

	case *ast.DoStmt:
		lp := &loop{kind: token.DO, label: "rip_loop" + g.next()}
		var body out
		body.w("for {")
		g.guard(&body)
		g.loopBody(&body, s.Body, sc, lp)
		if s.Until != nil {
			g.dir(&body, s.Until.Pos())
			body.w("if ", truthy(g.expr(s.Until, sc)), " {")
			body.w("break")
			body.w("}")
		}
		body.w("}")
		g.emitLabeled(o, s.At, lp, &body)

	case *ast.SelectStmt:
		x := g.expr(s.X, sc)
		sel := gexpr{"rip_sel" + g.next(), x.t, false}
		o.w("{")
		g.dir(o, s.At)
		o.w("var ", sel.code, " ", x.t.goType(), " = ", x.code)
		o.w("_ = ", sel.code)
		o.w("switch {")
		for _, c := range s.Cases {
			if len(c.Values) == 0 {
				continue
			}
			conds := make([]string, len(c.Values))
			for i, v := range c.Values {
				conds[i] = g.binary(v.Pos(), token.Eq, sel, g.expr(v, sc)).code
			}
			g.dir(o, c.Values[0].Pos())
			o.w("case ", strings.Join(conds, " || "), ":")
			g.nested(o, c.Body, sc)
		}
		if len(s.Else) > 0 {
			o.w("default:")
			g.nested(o, s.Else, sc)
		}
		o.w("}")
		o.w("}")

	case *ast.ExitStmt:
		if lp := g.findLoop(s, sc); lp != nil {
			o.w("break ", lp.label)
		}

	case *ast.EndStmt:
		o.w("rt.End()")

	case *ast.ReturnStmt:
		g.returnStmt(o, s, sc)

	case *ast.GotoStmt, *ast.GosubStmt, *ast.OnGotoStmt:
		word := "GOTO"
		if _, ok := s.(*ast.GosubStmt); ok {
			word = "GOSUB"
		}
		g.errorf(s.Pos(), diag.Syntax, "%s only works in classic mode; add line numbers, or use a loop or a FUNCTION", word)

	default:
		g.errorf(s.Pos(), kindInternal, "codegen does not handle %T yet", s)
	}
}

func (g *gen) forStmt(o *out, s *ast.ForStmt, sc *scope) {
	v := g.loopVar(s.Var, s.At, sc, true)
	id := g.next()
	from, to := g.expr(s.From, sc), g.expr(s.To, sc)
	step := gexpr{"int64(1)", tInt, true}
	if s.Step != nil {
		step = g.expr(s.Step, sc)
	}
	lp := &loop{kind: token.FOR, label: "rip_loop" + id}
	fromV, toV, stepV := "rip_from"+id, "rip_to"+id, "rip_step"+id
	T := v.t.goType()
	o.w("{")
	g.dir(o, s.At)
	for _, b := range []struct {
		e ast.Expr
		x gexpr
	}{{s.From, from}, {s.To, to}, {s.Step, step}} {
		g.checkValue(b.e, b.x, v.t, "", sc, fmt.Sprintf("the FOR variable %s is AS %s", s.Var, declName(v.t, "")))
	}
	o.w("var ", fromV, " ", T, " = ", coerce(from, v.t))
	g.dir(o, s.At)
	o.w("var ", toV, " ", T, " = ", coerce(to, v.t))
	g.dir(o, s.At)
	o.w("var ", stepV, " ", T, " = ", coerce(step, v.t))
	o.w(v.goName, " = ", fromV)
	var cond, post string
	if v.t.numeric() {
		cond = "(" + stepV + " >= 0 && " + v.goName + " <= " + toV + ") || (" + stepV + " < 0 && " + v.goName + " >= " + toV + ")"
		post = v.goName + " += " + stepV
	} else {
		cond = "rt.ForCond(" + v.goName + ", " + toV + ", " + stepV + ")"
		post = v.goName + " = rt.Add(" + v.goName + ", " + stepV + ")"
	}
	var body out
	body.w("for ", cond, " {")
	g.guard(&body)
	g.loopBody(&body, s.Body, sc, lp)
	g.dir(&body, s.At)
	body.w(post)
	body.w("}")
	g.emitLabeled(o, s.At, lp, &body)
	o.w("}")
}

// loopVar finds the variable a FOR or FOR EACH assigns.
func (g *gen) loopVar(name string, p token.Pos, sc *scope, numeric bool) *varInfo {
	v := g.lookup(canon(name), sc)
	if v == nil {
		g.errorf(p, kindInternal, "loop variable %s was not collected", name)
		return &varInfo{goName: "_", t: tAny}
	}
	if v.konst {
		g.errorf(p, diag.Syntax, "%s is a CONST, so it cannot be a loop variable", name)
	}
	if numeric && (v.t == tStr || v.t == tBool || v.decl == "MAP" || v.decl == "ARRAY" || v.decl == "DATE" || v.decl == "NIL") {
		g.errorf(p, diag.TypeMismatch, "the FOR variable %s is declared AS %s; it must be a NUMBER or INTEGER", name, v.decl)
	}
	return v
}

func (g *gen) loopBody(o *out, body []ast.Stmt, sc *scope, lp *loop) {
	sc.loops = append(sc.loops, lp)
	g.nested(o, body, sc)
	sc.loops = sc.loops[:len(sc.loops)-1]
}

// emitLabeled writes a loop, with its label only if an EXIT uses it (Go
// rejects unused labels). Re-emitting //line after the label keeps the loop
// header on the BASIC line of the loop statement.
func (g *gen) emitLabeled(o *out, p token.Pos, lp *loop, body *out) {
	if lp.used {
		o.w(lp.label, ":")
	}
	g.dir(o, p)
	o.appendOut(body)
}

func (g *gen) findLoop(s *ast.ExitStmt, sc *scope) *loop {
	for i := len(sc.loops) - 1; i >= 0; i-- {
		if sc.loops[i].kind == s.Loop {
			sc.loops[i].used = true
			return sc.loops[i]
		}
	}
	g.errorf(s.At, diag.Syntax, "EXIT %s is not inside a %s loop", s.Loop, s.Loop)
	return nil
}

func (g *gen) guard(o *out) {
	if g.opts.Guard {
		o.w("c.Guard()")
	}
}

func (g *gen) returnStmt(o *out, s *ast.ReturnStmt, sc *scope) {
	fn := sc.fn
	switch {
	case fn == nil:
		g.errorf(s.At, diag.Syntax, "RETURN only works inside a FUNCTION or SUB")
	case fn.isSub && s.Value != nil:
		g.errorf(s.At, diag.Syntax, "%s is a SUB, so RETURN cannot give a value; make it a FUNCTION", fn.decl.Name)
	case fn.isSub:
		o.w("return")
	case s.Value == nil:
		o.w("return ", zeroForDecl(fn.result, fn.resultDecl))
	default:
		val := g.expr(s.Value, sc)
		g.checkValue(s.Value, val, fn.result, fn.resultDecl, sc, fmt.Sprintf("%s returns AS %s", fn.decl.Name, declName(fn.result, fn.resultDecl)))
		o.w("return ", coerceDecl(val, fn.result, fn.resultDecl))
	}
}

// simpleStmt compiles the statements that work the same in both modes.
func (g *gen) simpleStmt(o *out, s ast.Stmt, sc *scope) bool {
	g.cur = s.Pos()
	switch s := s.(type) {
	case *ast.LetStmt:
		g.dir(o, s.At)
		g.assign(o, s.At, s.Target, s.Value, sc)
	case *ast.DimStmt:
		if s.Shared {
			g.sharedDim(o, s, sc)
			return true
		}
		v := g.lookup(canon(s.Name), sc)
		if v == nil {
			g.errorf(s.At, kindInternal, "DIM %s was not collected", s.Name)
			return true
		}
		g.dir(o, s.At)
		if s.Value != nil {
			val := g.expr(s.Value, sc)
			g.checkValue(s.Value, val, v.t, v.decl, sc, fmt.Sprintf("%s is AS %s", s.Name, declName(v.t, v.decl)))
			o.w(v.goName, " = ", coerceDecl(val, v.t, v.decl))
		} else {
			o.w(v.goName, " = ", zeroFor(v))
		}
	case *ast.ConstDecl:
		v := g.lookup(canon(s.Name), sc)
		if v == nil {
			g.errorf(s.At, kindInternal, "CONST %s was not collected", s.Name)
			return true
		}
		if v.goConst == "" {
			g.dir(o, s.At)
			o.w(v.goName, " = ", coerce(g.expr(s.Value, sc), v.t))
		}
	case *ast.PrintStmt:
		args := make([]string, len(s.Args))
		for i, a := range s.Args {
			args[i] = g.expr(a, sc).code
		}
		g.dir(o, s.At)
		o.w("rt.Print(", strings.Join(args, ", "), ")")
	case *ast.LogStmt:
		lvl, msg := g.expr(s.Level, sc).code, g.expr(s.Msg, sc).code
		fields := "nil"
		if s.Fields != nil {
			fields = "rt.AsMap(" + g.expr(s.Fields, sc).code + ")"
		}
		g.dir(o, s.At)
		o.w("rt.Log(c, ", lvl, ", ", msg, ", ", fields, ")")
	case *ast.ExprStmt:
		g.dir(o, s.At)
		if call, ok := s.X.(*ast.CallExpr); ok {
			o.w(g.call(call, sc, true).code)
		} else {
			o.w("_ = ", g.expr(s.X, sc).code)
		}
	default:
		return false
	}
	return true
}

// assign compiles target = value.
func (g *gen) assign(o *out, p token.Pos, target, value ast.Expr, sc *scope) {
	if g.sharedAssignHook(o, p, target, value, sc) {
		return
	}
	switch t := target.(type) {
	case *ast.Ident:
		v := g.lookup(canon(t.Name), sc)
		if v == nil {
			g.errorf(p, kindInternal, "variable %s was not collected", t.Name)
			return
		}
		if v.konst {
			g.errorf(p, diag.Syntax, "%s is a CONST, so it cannot change", t.Name)
			return
		}
		val := g.expr(value, sc)
		g.checkValue(value, val, v.t, v.decl, sc, fmt.Sprintf("%s is AS %s", t.Name, declName(v.t, v.decl)))
		o.w(v.goName, " = ", coerceDecl(val, v.t, v.decl))
	case *ast.MemberExpr:
		x := g.expr(t.X, sc)
		val := g.expr(value, sc)
		o.w("rt.SetMember(", x.code, ", ", strconv.Quote(t.Name), ", ", val.code, ")")
	case *ast.IndexExpr:
		x := g.expr(t.X, sc)
		i := g.expr(t.Index, sc)
		val := g.expr(value, sc)
		o.w("rt.SetIndex(", x.code, ", ", i.code, ", ", val.code, ")")
	default:
		g.errorf(p, diag.Syntax, "the left side of = must be a variable, a member like x.name, or an index like x[i]")
	}
}

// laterStmt compiles the statements of later tasks, in both modes. Each
// group lives in its own file, so the tasks building them don't share code:
// HTTP in http.go (tasks 2.1, 2.3, 2.6, 2.7) and errors in try.go (task 2.2).
// Statements that no task has built yet fail with a clear diagnostic instead
// of broken Go.
func (g *gen) laterStmt(o *out, s ast.Stmt, sc *scope) bool {
	switch s := s.(type) {
	case *ast.RouteStmt, *ast.GroupStmt, *ast.UseStmt, *ast.RespondStmt, *ast.ServeStmt:
		g.httpStmt(o, s, sc)
		return true
	case *ast.ThrowStmt, *ast.TryStmt:
		g.errorStmt(o, s, sc)
		return true
	case *ast.DBConnectStmt, *ast.TransactionStmt:
		g.dbStmt(o, s, sc)
		return true
	case *ast.TestDecl, *ast.ExpectStmt:
		g.testStmt(o, s, sc) // testing.go (task 4.2)
		return true
	case *ast.SpawnStmt, *ast.EveryStmt, *ast.ParallelStmt:
		g.concurrencyStmt(o, s, sc)
		return true
	}
	return false
}
