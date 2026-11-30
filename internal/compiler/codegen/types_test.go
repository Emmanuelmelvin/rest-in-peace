package codegen

import (
	"testing"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/ast"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
	"github.com/Emmanuelmelvin/rest-in-peace/rt"
)

// The compile-time type rules (types.go, task 8.3) must agree with the
// runtime they predict. These tests run the real rt operators and checks on
// sample values of every kind:
//
//   - sound: whenever the compiler says "certain to fail", every sample
//     fails at run time with ?TYPE MISMATCH ERROR (no false positives);
//   - complete: whenever every sample fails, the compiler says so.

var samples = map[kind][]rt.Value{
	kInt:   {int64(0), int64(7), int64(-3)},
	kNum:   {0.0, 2.5, -1.25, 4.0},
	kStr:   {"", "5", "abc"},
	kBool:  {true, false},
	kDec:   {rt.DecimalOf("1.50"), rt.DecimalOf("0")},
	kNil:   {nil},
	kMap:   {rt.MapOf("a", int64(1)), rt.MapOf()},
	kArray: {rt.ArrayOf(int64(1)), rt.ArrayOf()},
}

var allKinds = []kind{kInt, kNum, kStr, kBool, kDec, kNil, kMap, kArray}

// outcome runs f and reports whether it raised ?TYPE MISMATCH ERROR, or
// another error (division by zero), or nothing.
func outcome(f func()) (mismatch, other bool) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*rt.Error); ok && e.Kind == rt.KindTypeMismatch {
				mismatch = true
			} else {
				other = true
			}
		}
	}()
	f()
	return
}

var operators = map[token.Kind]func(a, b rt.Value){
	token.Plus:      func(a, b rt.Value) { rt.Add(a, b) },
	token.Minus:     func(a, b rt.Value) { rt.Sub(a, b) },
	token.Star:      func(a, b rt.Value) { rt.Mul(a, b) },
	token.Slash:     func(a, b rt.Value) { rt.Div(a, b) },
	token.Backslash: func(a, b rt.Value) { rt.IntDiv(a, b) },
	token.MOD:       func(a, b rt.Value) { rt.Mod(a, b) },
	token.Caret:     func(a, b rt.Value) { rt.Pow(a, b) },
	token.Lt:        func(a, b rt.Value) { rt.Lt(a, b) },
	token.Gt:        func(a, b rt.Value) { rt.Gt(a, b) },
	token.LtEq:      func(a, b rt.Value) { rt.Le(a, b) },
	token.GtEq:      func(a, b rt.Value) { rt.Ge(a, b) },
	token.Eq:        func(a, b rt.Value) { rt.Eq(a, b) },
	token.NotEq:     func(a, b rt.Value) { rt.Ne(a, b) },
	token.Amp:       func(a, b rt.Value) { rt.Concat(a, b) },
}

func TestBinaryRulesMatchRuntime(t *testing.T) {
	for op, run := range operators {
		// Pairs of known kinds, and a known kind next to an unknown one
		// (any sample of any kind could turn up there at run time).
		for _, a := range append(allKinds, kUnknown) {
			for _, b := range append(allKinds, kUnknown) {
				if a == kUnknown && b == kUnknown {
					continue
				}
				as, bs := samplesOf(a), samplesOf(b)
				all, none := true, true
				for _, x := range as {
					for _, y := range bs {
						mismatch, other := outcome(func() { run(x, y) })
						if mismatch {
							none = false
						} else if !other {
							all = false
						}
					}
				}
				msg := binaryError(op, a, b)
				if msg != "" && !all {
					t.Errorf("%s %s %s: compile error %q, but it can succeed at run time", a, op, b, msg)
				}
				if msg == "" && all && !none {
					t.Errorf("%s %s %s: always a TYPE MISMATCH at run time, but not reported at compile time", a, op, b)
				}
			}
		}
	}
}

func samplesOf(k kind) []rt.Value {
	if k != kUnknown {
		return samples[k]
	}
	var out []rt.Value
	for _, kk := range allKinds {
		out = append(out, samples[kk]...)
	}
	return out
}

func TestNegRuleMatchesRuntime(t *testing.T) {
	for _, k := range allKinds {
		all := true
		for _, v := range samples[k] {
			if mismatch, _ := outcome(func() { rt.Neg(v) }); !mismatch {
				all = false
			}
		}
		compileError := k.known() && !k.numeric() // checkNeg
		if compileError != all {
			t.Errorf("-%s: compile error %v, always fails at run time %v", k, compileError, all)
		}
	}
}

// boundaries are the runtime checks codegen emits for a destination.
var boundaries = []struct {
	want  typ
	decl  string
	check func(rt.Value)
}{
	{tInt, "", func(v rt.Value) { rt.AsInt(v) }},
	{tNum, "", func(v rt.Value) { rt.AsNum(v) }},
	{tStr, "", func(v rt.Value) { rt.AsStr(v) }},
	{tBool, "", func(v rt.Value) { rt.AsBool(v) }},
	{tDec, "", func(v rt.Value) { rt.AsDecimal(v) }},
	{tAny, "MAP", func(v rt.Value) { rt.CheckMap(v) }},
	{tAny, "ARRAY", func(v rt.Value) { rt.CheckArray(v) }},
	{tAny, "DATE", func(v rt.Value) { rt.CheckDate(v) }},
	{tAny, "NIL", func(v rt.Value) { rt.CheckNil(v) }},
}

func TestBoundaryRulesMatchRuntime(t *testing.T) {
	for _, bd := range boundaries {
		for _, k := range allKinds {
			all := true
			for _, v := range samples[k] {
				if mismatch, _ := outcome(func() { bd.check(v) }); !mismatch {
					all = false
				}
			}
			// A NUMBER that isn't a literal may be whole, so it can pass AS
			// INTEGER; the samples include 4.0 for that.
			ok := accepts(k, nil, bd.want, bd.decl)
			if !ok && !all {
				t.Errorf("%s into AS %s: compile error, but it can pass at run time", k, declName(bd.want, bd.decl))
			}
			if ok && all {
				t.Errorf("%s into AS %s: always fails at run time, but not reported at compile time", k, declName(bd.want, bd.decl))
			}
		}
	}
}

func TestNumberLiteralsIntoInteger(t *testing.T) {
	lit := func(text string) ast.Expr { return &ast.NumberLit{Text: text} }
	for _, tc := range []struct {
		e  ast.Expr
		ok bool
	}{
		{lit("3.0"), true},
		{lit("1e3"), true},
		{lit("2.5"), false},
		{&ast.UnaryExpr{Op: token.Minus, X: lit("0.5")}, false},
		{&ast.UnaryExpr{Op: token.Minus, X: lit("4.0")}, true},
	} {
		if got := accepts(kNum, tc.e, tInt, ""); got != tc.ok {
			t.Errorf("accepts(%#v into INTEGER) = %v, want %v", tc.e, got, tc.ok)
		}
	}
}
