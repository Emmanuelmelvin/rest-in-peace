package codegen

import (
	"fmt"
	"math"
	"strconv"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// Compile-time type mismatches (task 8.3, Requirement 17.6).
//
// Codegen already knows the static type of many expressions: literals, typed
// DIMs, CONSTs, typed parameters, function results, built-in results and
// arithmetic on those. Wherever it emits a runtime check (rt.AsStr,
// rt.CheckMap, …) or an operator helper (rt.Sub, rt.Lt, …) whose operands it
// knows, and that check or operator is certain to fail, the mistake is
// reported now instead of on the first request that reaches the line.
//
// The rules mirror rt exactly (rt/ops.go, rt/convert.go, rt/decimal.go). A
// value codegen doesn't know (an untyped variable, req.body, a SQL row, a Go
// value) is never an error here: it keeps its runtime check.

// kind is what is known about a value at compile time.
type kind int

const (
	kUnknown kind = iota
	kInt
	kNum
	kStr
	kBool
	kDec
	kNil
	kMap
	kArray
)

func (k kind) String() string {
	return [...]string{"ANY", "INTEGER", "NUMBER", "STRING", "BOOLEAN", "DECIMAL", "NIL", "MAP", "ARRAY"}[k]
}

// article is "a" or "an" before the type name, as the runtime messages say it.
func (k kind) article() string {
	switch k {
	case kInt, kArray, kUnknown:
		return "an " + k.String()
	case kNil:
		return "NIL"
	}
	return "a " + k.String()
}

func (k kind) known() bool   { return k != kUnknown }
func (k kind) number() bool  { return k == kInt || k == kNum }
func (k kind) numeric() bool { return k == kInt || k == kNum || k == kDec } // + - * / and comparisons

// kindOf is what codegen knows about e, compiled as x.
func (g *gen) kindOf(e ast.Expr, x gexpr, sc *scope) kind {
	switch x.t {
	case tInt:
		return kInt
	case tNum:
		return kNum
	case tStr:
		return kStr
	case tBool:
		return kBool
	case tDec:
		return kDec
	}
	if k, ok := g.kinds[e]; ok {
		return k
	}
	switch e := e.(type) {
	case *ast.NilLit:
		return kNil
	case *ast.CallExpr:
		// A FUNCTION declared AS MAP or AS ARRAY checks what it returns.
		if id, ok := e.Fn.(*ast.Ident); ok {
			if fn := g.funcs[canon(id.Name)]; fn != nil {
				switch fn.resultDecl {
				case "MAP":
					return kMap
				case "ARRAY":
					return kArray
				}
			}
		}
	case *ast.MapLit:
		return kMap
	case *ast.ArrayLit:
		return kArray
	case *ast.Ident:
		// AS MAP and AS ARRAY are enforced on every assignment, so the
		// variable always holds one (rt.CheckMap, rt.CheckArray).
		if v := g.lookup(canon(e.Name), sc); v != nil {
			switch v.decl {
			case "MAP":
				return kMap
			case "ARRAY":
				return kArray
			}
		}
	}
	return kUnknown
}

// accepts reports whether a value of kind k (written as e) can pass the
// runtime check for a destination of Go type want and declared type decl.
// It is false only when the check is certain to fail.
func accepts(k kind, e ast.Expr, want typ, decl string) bool {
	if !k.known() {
		return true
	}
	switch want {
	case tInt: // rt.AsInt: an INTEGER, or a NUMBER that is whole
		if k == kNum {
			f, ok := numberLiteral(e)
			return !ok || f == math.Trunc(f)
		}
		return k == kInt
	case tNum: // rt.AsNum
		return k.number()
	case tStr: // rt.AsStr
		return k == kStr
	case tBool: // rt.AsBool
		return k == kBool
	case tDec: // rt.AsDecimal
		return k.numeric()
	}
	switch decl {
	case "MAP": // rt.CheckMap: a MAP, not NIL
		return k == kMap
	case "ARRAY": // rt.CheckArray
		return k == kArray
	case "DATE": // rt.CheckDate: only DATE values, which codegen never knows statically
		return false
	case "NIL": // rt.CheckNil
		return k == kNil
	}
	return true
}

// numberLiteral returns the value of a number literal, possibly negated.
func numberLiteral(e ast.Expr) (float64, bool) {
	neg := false
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.Minus {
		neg, e = true, u.X
	}
	n, ok := e.(*ast.NumberLit)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(n.Text, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		f = -f
	}
	return f, true
}

// declName is how a destination's type is written: AS INTEGER, AS MAP, …
func declName(want typ, decl string) string {
	if decl != "" {
		return decl
	}
	switch want {
	case tInt:
		return "INTEGER"
	case tNum:
		return "NUMBER"
	case tStr:
		return "STRING"
	case tBool:
		return "BOOLEAN"
	case tDec:
		return "DECIMAL"
	}
	return "ANY"
}

// convertHint suggests how to get a value of the wanted type, as the runtime
// messages do.
func convertHint(want typ, decl string, k kind) string {
	switch {
	case want == tStr:
		return " — use STR() to turn a value into text"
	case want == tDec && k == kStr:
		return ` — use DECIMAL("…") to make one from text`
	case (want == tInt || want == tNum) && k == kStr:
		return " — use VAL() to read a number from text"
	case want == tNum && k == kDec:
		return " — declare it AS DECIMAL to keep the exact value"
	case want == tInt && k == kNum:
		return " — use INT() to drop the fraction"
	case decl == "MAP" && k == kNil:
		return ` — an AS MAP variable always holds a map; use {} for an empty one`
	case decl == "ARRAY" && k == kNil:
		return " — an AS ARRAY variable always holds an array; use [] for an empty one"
	}
	return ""
}

// checkValue reports a value that can never pass the runtime check of its
// destination. what describes the destination, as in "COUNT is AS INTEGER"
// or "argument 1 of TAX (AMOUNT AS DECIMAL) must be a DECIMAL"; it should
// read well followed by ", but this is a STRING".
func (g *gen) checkValue(e ast.Expr, x gexpr, want typ, decl string, sc *scope, what string) {
	if e == nil {
		return
	}
	k := g.kindOf(e, x, sc)
	if accepts(k, e, want, decl) {
		return
	}
	this := "this is " + k.article()
	if k == kNum && want == tInt {
		this = "this NUMBER isn't whole"
	}
	g.errorf(e.Pos(), diag.TypeMismatch, "%s, but %s%s", what, this, convertHint(want, decl, k))
}

// checkBinary reports x op y when rt's operator is certain to fail.
func (g *gen) checkBinary(e *ast.BinaryExpr, x, y gexpr, sc *scope) {
	if msg := binaryError(e.Op, g.kindOf(e.X, x, sc), g.kindOf(e.Y, y, sc)); msg != "" {
		g.errorf(e.At, diag.TypeMismatch, "%s", msg)
	}
}

// binaryError is the message for a op b when rt's operator is certain to
// fail on values of kinds a and b, or "" when it may succeed.
func binaryError(opKind token.Kind, a, b kind) string {
	op := opKind.String()
	both := fmt.Sprintf("%s and %s", a, b)
	// one names the operand that is certainly wrong, and the other one too
	// when it is known.
	one := func(bad kind) string {
		if a.known() && b.known() {
			return both
		}
		return bad.article()
	}
	arithBad := func(k kind) bool { return k.known() && !k.numeric() }
	switch opKind {
	case token.Minus, token.Star, token.Slash:
		// rt.arith: both sides must be INTEGER, NUMBER or DECIMAL.
		if arithBad(a) || arithBad(b) {
			bad := a
			if !arithBad(a) {
				bad = b
			}
			return fmt.Sprintf("cannot use %s on %s%s", op, one(bad), arithHint(bad))
		}
	case token.Plus:
		// rt.Add concatenates when either side is a STRING, so a value
		// that isn't known could still be one.
		if a == kStr || b == kStr || !a.known() || !b.known() {
			return ""
		}
		if arithBad(a) || arithBad(b) {
			return "cannot use + on " + both
		}
	case token.Backslash, token.MOD, token.Caret:
		// rt.IntDiv, rt.Mod and rt.Pow take INTEGER and NUMBER only.
		bad := kUnknown
		switch {
		case a.known() && !a.number():
			bad = a
		case b.known() && !b.number():
			bad = b
		}
		if bad.known() {
			hint := arithHint(bad)
			if bad == kDec {
				hint = fmt.Sprintf(" — %s works on INTEGER and NUMBER only; use ROUND() for DECIMAL money", op)
			}
			return fmt.Sprintf("cannot use %s on %s%s", op, one(bad), hint)
		}
	case token.Lt, token.Gt, token.LtEq, token.GtEq:
		// rt.Lt: two numbers (DECIMAL included) or two STRINGs.
		never := func(k kind) bool { return k == kBool || k == kNil || k == kMap || k == kArray }
		switch {
		case never(a) || never(b):
			return fmt.Sprintf("cannot compare %s with %s", nameOr(a), nameOr(b))
		case a == kStr && b.known() && b != kStr, b == kStr && a.known() && a != kStr:
			return fmt.Sprintf("cannot compare %s with %s — use VAL() or STR() so both sides are the same type", a, b)
		}
	}
	return ""
}

// nameOr names a kind in a comparison message, or says "a value" when unknown.
func nameOr(k kind) string {
	if k.known() {
		return k.String()
	}
	return "a value"
}

func arithHint(k kind) string {
	if k == kStr {
		return " — use VAL() to read a number from text, or & to join text"
	}
	return ""
}

// checkNeg reports unary minus on a value that is certainly not a number.
func (g *gen) checkNeg(e *ast.UnaryExpr, x gexpr, sc *scope) {
	if k := g.kindOf(e.X, x, sc); k.known() && !k.numeric() {
		g.errorf(e.At, diag.TypeMismatch, "cannot use - on %s%s", k.article(), arithHint(k))
	}
}

// wanted names what a destination needs, as in "must be a STRING".
func wanted(want typ, decl string) string {
	switch decl {
	case "NIL":
		return "NIL"
	case "", "ANY":
	default:
		if want == tAny {
			return map[string]string{"MAP": "a MAP", "ARRAY": "an ARRAY", "DATE": "a DATE"}[decl]
		}
	}
	return map[typ]kind{tInt: kInt, tNum: kNum, tStr: kStr, tBool: kBool, tDec: kDec}[want].article()
}

// noteKind remembers what is known about e when its compiled form r is a
// dynamic rt.Value, so the expression around it can use it.
func (g *gen) noteKind(e ast.Expr, r gexpr, k kind) {
	if r.t != tAny || !k.known() {
		return
	}
	if g.kinds == nil {
		g.kinds = map[ast.Expr]kind{}
	}
	g.kinds[e] = k
}

// binaryKind is the kind of x op y when rt's result is certain: DECIMAL
// arithmetic stays DECIMAL (rt.decimalArith).
func binaryKind(op token.Kind, a, b kind) kind {
	switch op {
	case token.Plus, token.Minus, token.Star, token.Slash:
		if a.numeric() && b.numeric() && (a == kDec || b == kDec) {
			return kDec
		}
	}
	return kUnknown
}
